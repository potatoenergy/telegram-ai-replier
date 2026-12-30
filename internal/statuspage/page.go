package statuspage

import (
	"html/template"
	"io"
)

type Data struct {
	StatusText      string
	StatusClass     string
	Issues          []string
	ModeLabel       string
	AIProvider      string
	AIModel         string
	MinDelay        int
	MaxDelay        int
	Probability     float64
	MaxLength       int
	IgnoreIDs       string
	IgnorePatterns  string
	ShowDiagnostics bool
	APITime         float64
	APIIP           string
	ProxyEnabled    bool
	RateLimiterType string
}

func Render(w io.Writer, d Data) error { return tpl.Execute(w, d) }

var tpl = template.Must(template.New("status").Parse(pageHTML))

const pageHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Telegram AI Replier Status</title>
<style>
:root {
    --tg-primary: #0088cc; --tg-bg: #f0f0f0; --tg-bg-dark: #ffffff;
    --tg-text-primary: #000000; --tg-text-secondary: #8e8e93;
    --tg-status-ok: #00c853; --tg-status-error: #ff1744;
    --tg-border: #e0e0e0; --tg-radius: 8px;
    --tg-spacing-sm: 8px; --tg-spacing-md: 16px; --tg-spacing-lg: 24px;
}
@media (prefers-color-scheme: dark) {
    :root { --tg-bg: #0b0f15; --tg-bg-dark: #1a1f26; --tg-text-primary: #ffffff;
            --tg-text-secondary: #aaaaaa; --tg-border: #3a3a3c; }
}
* { box-sizing: border-box; }
body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
       background-color: var(--tg-bg); margin: 0; padding: var(--tg-spacing-md);
       color: var(--tg-text-primary); display: flex; justify-content: center; align-items: center;
       min-height: 100vh; line-height: 1.6; }
.container { background-color: var(--tg-bg-dark); border-radius: var(--tg-radius);
             box-shadow: 0 2px 8px rgba(0,0,0,0.1); padding: var(--tg-spacing-lg); max-width: 600px; width: 100%; }
.header { margin-bottom: var(--tg-spacing-lg); text-align: center; }
.header h1 { font-size: 24px; font-weight: 600; margin: 0 0 var(--tg-spacing-sm) 0; }
.header p { font-size: 15px; color: var(--tg-text-secondary); margin: 0; }
.status-box { background-color: var(--tg-bg); border-radius: var(--tg-radius); padding: var(--tg-spacing-md);
              margin: var(--tg-spacing-md) 0; font-weight: 500; font-size: 18px; display: flex;
              flex-direction: column; align-items: center; justify-content: center; }
.status-ok { color: var(--tg-status-ok); }
.status-error { color: var(--tg-status-error); }
.issues-list { margin: 12px 0 0 0; padding: 12px 0 0 0; list-style: none; text-align: left;
               font-size: 13px; font-family: 'SF Mono', Monaco, monospace; width: 100%;
               border-top: 1px solid var(--tg-border); }
.issues-list li { margin-bottom: 6px; color: var(--tg-status-error); word-break: break-word;
                  padding-left: 20px; position: relative; }
.issues-list li::before { content: "•"; position: absolute; left: 8px; color: var(--tg-status-error); }
.info-section { margin: var(--tg-spacing-lg) 0; }
.info-section h2 { font-size: 14px; font-weight: 600; color: var(--tg-text-secondary);
                   margin: 0 0 var(--tg-spacing-md) 0; padding-bottom: var(--tg-spacing-sm);
                   border-bottom: 1px solid var(--tg-border); text-transform: uppercase; letter-spacing: 0.5px; }
.info-item { display: flex; justify-content: space-between; align-items: center;
             padding: var(--tg-spacing-sm) 0; border-bottom: 1px solid var(--tg-border); gap: var(--tg-spacing-md); }
.info-item:last-child { border-bottom: none; }
.info-label { font-weight: 500; font-size: 14px; flex-shrink: 0; }
.info-value { font-family: 'SF Mono', Monaco, monospace; font-size: 13px; color: var(--tg-text-secondary);
              word-break: break-all; text-align: right; flex: 1; min-width: 0; }
.details-section { margin-top: var(--tg-spacing-lg); padding-top: var(--tg-spacing-lg);
                   border-top: 1px solid var(--tg-border); }
.details-section h2 { font-size: 14px; font-weight: 600; color: var(--tg-text-secondary);
                      margin: 0 0 var(--tg-spacing-md) 0; text-transform: uppercase; letter-spacing: 0.5px; }
.details-section p { font-size: 14px; margin: 0 0 var(--tg-spacing-md) 0; line-height: 1.6; }
.footer { margin-top: var(--tg-spacing-lg); padding-top: var(--tg-spacing-md);
          border-top: 1px solid var(--tg-border); color: var(--tg-text-secondary); font-size: 12px; text-align: center; }
@media (max-width: 600px) {
    body { padding: var(--tg-spacing-sm); }
    .container { padding: var(--tg-spacing-md); }
    .header h1 { font-size: 20px; }
    .info-item { flex-direction: column; align-items: flex-start; gap: var(--tg-spacing-sm); }
    .info-value { text-align: left; width: 100%; }
}
</style>
</head>
<body>
<div class="container">
    <div class="header"><h1>Telegram AI Replier</h1><p>Status Dashboard</p></div>
    <div class="status-box {{.StatusClass}}">
        <div>{{.StatusText}}</div>
        {{if .Issues}}<ul class="issues-list">{{range .Issues}}<li>{{.}}</li>{{end}}</ul>{{end}}
    </div>
    <div class="info-section">
        <h2>System Information</h2>
        <div class="info-item"><span class="info-label">Update Method:</span><span class="info-value">{{.ModeLabel}}</span></div>
        <div class="info-item"><span class="info-label">AI Provider:</span><span class="info-value">{{.AIProvider}}</span></div>
        <div class="info-item"><span class="info-label">Model:</span><span class="info-value">{{.AIModel}}</span></div>
        <div class="info-item"><span class="info-label">Status:</span><span class="info-value">Active</span></div>
    </div>
    <div class="info-section">
        <h2>Safety &amp; Timing</h2>
        <div class="info-item"><span class="info-label">Response Delay:</span><span class="info-value">{{.MinDelay}}-{{.MaxDelay}}ms</span></div>
        <div class="info-item"><span class="info-label">Response Probability:</span><span class="info-value">{{.Probability}}</span></div>
        <div class="info-item"><span class="info-label">Max Message Length:</span><span class="info-value">{{.MaxLength}}</span></div>
        <div class="info-item"><span class="info-label">Ignore User IDs:</span><span class="info-value">{{.IgnoreIDs}}</span></div>
        <div class="info-item"><span class="info-label">Ignore Patterns:</span><span class="info-value">{{.IgnorePatterns}}</span></div>
    </div>
    {{if .ShowDiagnostics}}
    <div class="info-section">
        <h2>Diagnostic Information</h2>
        <div class="info-item"><span class="info-label">API Response Time:</span><span class="info-value">{{.APITime}}s</span></div>
        <div class="info-item"><span class="info-label">API Remote IP:</span><span class="info-value">{{.APIIP}}</span></div>
        <div class="info-item"><span class="info-label">Proxy:</span><span class="info-value">{{if .ProxyEnabled}}Enabled{{else}}Disabled{{end}}</span></div>
        <div class="info-item"><span class="info-label">Rate Limiter Type:</span><span class="info-value">{{.RateLimiterType}}</span></div>
    </div>
    {{end}}
    <div class="details-section">
        <h2>About</h2>
        <p>This service automatically processes messages from a Telegram Business account using artificial intelligence.</p>
        <p><strong>Repository:</strong> <a href="https://github.com/potatoenergy/telegram-ai-replier" target="_blank" style="color: var(--tg-primary);">GitHub</a></p>
    </div>
    <div class="footer"><p>Status Page | Telegram AI Replier</p></div>
</div>
</body>
</html>`