//go:build !linux

package webservice // 改为你实际所在的 package 名

func collectPlatformGroups(resp *SystemInfoResp, general *SystemCheckGroup) []SystemCheckGroup {
	return nil
}
