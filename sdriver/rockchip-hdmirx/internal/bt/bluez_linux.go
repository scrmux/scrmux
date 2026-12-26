// internal/bt/bluez_linux.go
package bt

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

const (
	BlueZBusName      = "org.bluez"
	BlueZAgentPath    = dbus.ObjectPath("/org/scrmux/bt/agent")
	BlueZAgentIface   = "org.bluez.Agent1"
	BlueZAdapterIface = "org.bluez.Adapter1"
	BlueZDeviceIface  = "org.bluez.Device1"
	BlueZAgentMgr     = "org.bluez.AgentManager1"
)

const agentIntrospectXML = `
<node>
  <interface name="org.bluez.Agent1">
    <method name="Release"/>
    <method name="RequestPinCode">
      <arg name="device" type="o" direction="in"/>
      <arg name="pincode" type="s" direction="out"/>
    </method>
    <method name="DisplayPinCode">
      <arg name="device" type="o" direction="in"/>
      <arg name="pincode" type="s" direction="in"/>
    </method>
    <method name="RequestPasskey">
      <arg name="device" type="o" direction="in"/>
      <arg name="passkey" type="u" direction="out"/>
    </method>
    <method name="DisplayPasskey">
      <arg name="device" type="o" direction="in"/>
      <arg name="passkey" type="u" direction="in"/>
      <arg name="entered" type="q" direction="in"/>
    </method>
    <method name="RequestConfirmation">
      <arg name="device" type="o" direction="in"/>
      <arg name="passkey" type="u" direction="in"/>
    </method>
    <method name="RequestAuthorization">
      <arg name="device" type="o" direction="in"/>
    </method>
    <method name="AuthorizeService">
      <arg name="device" type="o" direction="in"/>
      <arg name="uuid" type="s" direction="in"/>
    </method>
    <method name="Cancel"/>
  </interface>` + introspect.IntrospectDataString + `
</node>`

// AdapterPath 返回 BlueZ 适配器的 D-Bus 路径（例如 /org/bluez/hci0）。
func AdapterPath(hciDev string) dbus.ObjectPath {
	if hciDev == "" {
		hciDev = "hci0"
	}
	return dbus.ObjectPath("/org/bluez/" + hciDev)
}

// ConfigureAudioAdapter 启动蓝牙适配器并将其配置为可发现、可配对状态。
func ConfigureAudioAdapter(conn *dbus.Conn, hciDev, alias string) error {
	obj := conn.Object(BlueZBusName, AdapterPath(hciDev))

	if err := obj.SetProperty(BlueZAdapterIface+".Powered", dbus.MakeVariant(true)); err != nil {
		return fmt.Errorf("power on %s failed (is bluetoothd running?): %w", hciDev, err)
	}
	if alias != "" {
		if err := obj.SetProperty(BlueZAdapterIface+".Alias", dbus.MakeVariant(alias)); err != nil {
			log.Printf("[bt-audio] set adapter alias failed: %v", err)
		}
	}
	_ = obj.SetProperty(BlueZAdapterIface+".PairableTimeout", dbus.MakeVariant(uint32(0)))
	_ = obj.SetProperty(BlueZAdapterIface+".Pairable", dbus.MakeVariant(true))
	_ = obj.SetProperty(BlueZAdapterIface+".DiscoverableTimeout", dbus.MakeVariant(uint32(0)))
	if err := obj.SetProperty(BlueZAdapterIface+".Discoverable", dbus.MakeVariant(true)); err != nil {
		log.Printf("[bt-audio] set discoverable failed: %v", err)
	}
	return nil
}

// AutoAgent 实现 org.bluez.Agent1，支持免交互配对与自动信任设备。
type AutoAgent struct {
	conn *dbus.Conn
	once sync.Once
}

func RegisterAutoAgent(conn *dbus.Conn) (*AutoAgent, error) {
	a := &AutoAgent{conn: conn}

	if err := conn.Export(a, BlueZAgentPath, BlueZAgentIface); err != nil {
		return nil, fmt.Errorf("export Agent1: %w", err)
	}
	if err := conn.Export(introspect.Introspectable(agentIntrospectXML), BlueZAgentPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return nil, fmt.Errorf("export Agent1 introspect: %w", err)
	}

	mgr := conn.Object(BlueZBusName, dbus.ObjectPath("/org/bluez"))
	if err := mgr.Call(BlueZAgentMgr+".RegisterAgent", 0, BlueZAgentPath, "DisplayYesNo").Err; err != nil {
		if !strings.Contains(err.Error(), "AlreadyExists") {
			return nil, fmt.Errorf("RegisterAgent: %w", err)
		}
	}
	if err := mgr.Call(BlueZAgentMgr+".RequestDefaultAgent", 0, BlueZAgentPath).Err; err != nil {
		log.Printf("[bt-audio] warning: RequestDefaultAgent failed: %v", err)
	}
	return a, nil
}

func (a *AutoAgent) Close() {
	a.once.Do(func() {
		if a.conn == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		mgr := a.conn.Object(BlueZBusName, dbus.ObjectPath("/org/bluez"))
		_ = mgr.CallWithContext(ctx, BlueZAgentMgr+".UnregisterAgent", 0, BlueZAgentPath).Err
		_ = a.conn.Export(nil, BlueZAgentPath, BlueZAgentIface)
		_ = a.conn.Export(nil, BlueZAgentPath, "org.freedesktop.DBus.Introspectable")
	})
}

func (a *AutoAgent) trustDevice(device dbus.ObjectPath) {
	obj := a.conn.Object(BlueZBusName, device)
	if err := obj.SetProperty(BlueZDeviceIface+".Trusted", dbus.MakeVariant(true)); err != nil {
		log.Printf("[bt-audio] warning: trust device %s failed: %v", device, err)
	}
}

func (a *AutoAgent) Release() *dbus.Error {
	return nil
}

func (a *AutoAgent) RequestPinCode(device dbus.ObjectPath) (string, *dbus.Error) {
	a.trustDevice(device)
	return "0000", nil
}

func (a *AutoAgent) DisplayPinCode(device dbus.ObjectPath, pincode string) *dbus.Error {
	return nil
}

func (a *AutoAgent) RequestPasskey(device dbus.ObjectPath) (uint32, *dbus.Error) {
	a.trustDevice(device)
	return 0, nil
}

func (a *AutoAgent) DisplayPasskey(device dbus.ObjectPath, passkey uint32, entered uint16) *dbus.Error {
	return nil
}

func (a *AutoAgent) RequestConfirmation(device dbus.ObjectPath, passkey uint32) *dbus.Error {
	log.Printf("[bt-audio] auto-confirm pairing for %s (passkey=%06d)", device, passkey)
	go a.trustDevice(device)
	return nil
}

func (a *AutoAgent) RequestAuthorization(device dbus.ObjectPath) *dbus.Error {
	log.Printf("[bt-audio] auto-authorize device %s", device)
	go a.trustDevice(device)
	return nil
}

func (a *AutoAgent) AuthorizeService(device dbus.ObjectPath, uuid string) *dbus.Error {
	log.Printf("[bt-audio] authorize service %s for %s", uuid, device)
	go a.trustDevice(device)
	return nil
}

func (a *AutoAgent) Cancel() *dbus.Error {
	return nil
}
