# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| 2.x     | :white_check_mark: |
| < 2.0   | :x:                |

## Security Boundaries & Threat Model

Scrmux provides low-latency remote screen streaming, input control, and extensibility through plugins and AI/MCP integrations. Please understand the following security boundaries when deploying or using Scrmux:

### 1. Third-Party Plugins (Explicit Trust Model)
* **No Browser-Level Sandbox:** Plugins are loaded as native ES Modules in the same origin and DOM context as the web client. They are **not** isolated by a hard security sandbox.
* **Purpose of Frontend Permissions:** Manifest permissions (`input`, `clipboard`, `screen`, `ui`, `network`, `storage`) serve as transparency disclosures for users and guardrails for developers—**not** as a security boundary against malicious code. A malicious plugin can access the page DOM, `localStorage`, and same-origin APIs.
* **User Responsibility:** Only install plugins from trusted sources or audited repositories. Review the source code before loading custom URLs via Developer Mode or changing the default plugin registry.

### 2. Server-Side vs. Client-Side Enforcement
* Real access control (such as view-only vs. input vs. advanced shell/file access) is enforced strictly on the **server side** via authentication and session permission masks.
* Do **not** rely on hiding UI buttons or disabling frontend plugins to restrict untrusted viewers; always issue properly scoped credentials or share links with the minimum required permissions.

### 3. MCP Agent & Autonomous Tool Extensions
* **Prompt Injection Risk:** When using the MCP Agent, untrusted content displayed on the remote screen (e.g., web pages, chat messages, documents) may contain prompt injections that attempt to hijack agent actions.
* **Custom JS Execution (`agent_tool`):** Worker-based JS runner tools isolate execution from the main UI thread to prevent freezes and accidental DOM mutations, but they still run under the same origin and are **not** a hard sandbox against intentional exploit payloads.
* **User Responsibility:** Supervise autonomous agent sessions, avoid enabling high-privilege tools (such as arbitrary JS execution or full device control) while interacting with untrusted content, and protect your LLM API keys and MCP endpoints.

### 4. Deployment & Network Exposure
* Remote screen and control interfaces are high-privilege surfaces.
* Always serve Scrmux over **HTTPS / WSS** outside of `localhost`, enable strong authentication, and prefer placing self-hosted instances behind a private network (e.g., VPN, WireGuard, Tailscale) or strict reverse-proxy access controls rather than exposing them directly to the public internet.

## Vulnerability Scope

* **In Scope:** Authentication or token bypass, server-side permission mask bypass (e.g., a view-only session sending input or executing advanced commands), server-side RCE / path traversal / SSRF, and XSS or CSRF vulnerabilities that do **not** require installing an untrusted plugin.
* **Out of Scope (Expected Behavior):** Arbitrary JS execution or data access resulting from a user explicitly installing an untrusted third-party plugin or loading an untrusted Dev URL; unintended actions taken by an LLM agent due to prompt injection on a screen the user explicitly authorized the agent to control.

## Reporting a Vulnerability

Please **do not** open public GitHub issues for security vulnerabilities.

Send a detailed report to **dukihiroi@gmail.com** including:
* Affected version(s) and deployment setup
* Clear reproduction steps or proof-of-concept
* Potential impact and any suggested remediation

We will acknowledge receipt as soon as possible and coordinate disclosure once a fix is available.