import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const app_url = process.argv[2];
if (!app_url) {
	console.error("usage: node smoke.mjs <app-url>");
	process.exit(2);
}

const chrome_bin = process.env.CHROME_BIN || "chromium";
const chrome_profile = fs.mkdtempSync("/tmp/git-evac-chromium-");
const chrome_stderr = [];

function cleanup() {
	try {
		fs.rmSync(chrome_profile, { recursive: true, force: true });
	} catch (_) {}
}

function sleep(ms) {
	return new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitForFile(file_path, timeout_ms) {
	const deadline = Date.now() + timeout_ms;
	while (Date.now() < deadline) {
		if (fs.existsSync(file_path)) {
			const content = fs.readFileSync(file_path, "utf8").trim();
			if (content !== "") {
				return content;
			}
		}
		await sleep(50);
	}
	throw new Error("timeout waiting for " + file_path);
}

class CDP {
	constructor(ws_url) {
		this.ws_url = ws_url;
		this.next_id = 1;
		this.pending = new Map();
		this.event_waiters = [];
		this.exceptions = [];
		this.console_errors = [];
		this.console_logs = [];
	}

	async connect() {
		this.ws = new WebSocket(this.ws_url);
		await new Promise((resolve, reject) => {
			const timer = setTimeout(() => reject(new Error("CDP websocket open timeout")), 10000);
			this.ws.addEventListener("open", () => {
				clearTimeout(timer);
				resolve();
			});
			this.ws.addEventListener("error", (event) => {
				clearTimeout(timer);
				reject(new Error("CDP websocket error: " + (event.message || "unknown")));
			});
		});

		this.ws.addEventListener("message", (event) => {
			let message;
			try {
				message = JSON.parse(event.data);
			} catch (_) {
				return;
			}

			if (message.id) {
				const pending = this.pending.get(message.id);
				if (pending) {
					this.pending.delete(message.id);
					if (message.error) {
						pending.reject(new Error(message.error.message || JSON.stringify(message.error)));
					} else {
						pending.resolve(message.result || {});
					}
				}
				return;
			}

			if (message.method === "Runtime.exceptionThrown") {
				const details = message.params && message.params.exceptionDetails;
				let text = "Runtime exception";
				if (details) {
					if (details.exception && details.exception.description) {
						text = details.exception.description;
					} else if (details.text) {
						text = details.text;
					}
				}
				this.exceptions.push(text);
			}

			if (message.method === "Runtime.consoleAPICalled") {
				const params = message.params || {};
				const text = (params.args || []).map((arg) => {
					if (arg.value !== undefined) return String(arg.value);
					if (arg.description !== undefined) return String(arg.description);
					return "";
				}).join(" ");
				const entry = { type: params.type, text };
				this.console_logs.push(entry);
				if (params.type === "error") {
					this.console_errors.push(text);
				}
			}

			if (message.method === "Log.entryAdded") {
				const entry = message.params && message.params.entry;
				if (entry && entry.level === "error") {
					this.console_errors.push(entry.text || "log error");
				}
			}

			const remaining = [];
			for (const waiter of this.event_waiters) {
				if (waiter.method === message.method) {
					waiter.resolve(message.params || {});
				} else {
					remaining.push(waiter);
				}
			}
			this.event_waiters = remaining;
		});
	}

	async send(method, params = {}) {
		const id = this.next_id++;
		return new Promise((resolve, reject) => {
			this.pending.set(id, { resolve, reject });
			this.ws.send(JSON.stringify({ id, method, params }));
		});
	}

	waitForEvent(method, timeout_ms) {
		return new Promise((resolve, reject) => {
			const waiter = {
				method,
				resolve: (params) => {
					clearTimeout(timer);
					resolve(params);
				},
			};
			const timer = setTimeout(() => {
				this.event_waiters = this.event_waiters.filter((item) => item !== waiter);
				reject(new Error("timeout waiting for CDP event " + method));
			}, timeout_ms);
			this.event_waiters.push(waiter);
		});
	}

	async evaluate(expression) {
		const result = await this.send("Runtime.evaluate", {
			expression,
			returnByValue: true,
			awaitPromise: true,
		});
		if (result.exceptionDetails) {
			const details = result.exceptionDetails;
			const message = (details.exception && details.exception.description) || details.text || "evaluation failed";
			throw new Error("page evaluation failed: " + message);
		}
		return result.result ? result.result.value : undefined;
	}

	async waitFor(expression, timeout_ms = 10000) {
		const deadline = Date.now() + timeout_ms;
		let last_error = null;
		while (Date.now() < deadline) {
			try {
				if (await this.evaluate(expression)) {
					return true;
				}
				last_error = null;
			} catch (error) {
				// Execution context may be destroyed during navigation; retry.
				last_error = error;
			}
			await sleep(75);
		}
		if (last_error) {
			throw new Error("timeout waiting for page condition: " + last_error.message);
		}
		throw new Error("timeout waiting for page condition: " + expression);
	}

	close() {
		try {
			this.ws.close();
		} catch (_) {}
	}
}

let chrome = null;

try {

	const chrome_env = { ...process.env };
	delete chrome_env.DISPLAY;
	delete chrome_env.WAYLAND_DISPLAY;
	chrome = spawn(chrome_bin, [
		"--headless=new",
		"--ozone-platform=headless",
		"--no-sandbox",
		"--disable-setuid-sandbox",
		"--disable-gpu",
		"--disable-dev-shm-usage",
		"--no-first-run",
		"--no-default-browser-check",
		"--password-store=basic",
		"--remote-allow-origins=*",
		"--remote-debugging-port=0",
		"--user-data-dir=" + chrome_profile,
		app_url,
	], { stdio: ["ignore", "pipe", "pipe"], env: chrome_env });

	chrome.stderr.on("data", (chunk) => {
		chrome_stderr.push(chunk.toString());
	});

	let early_exit = false;
	chrome.on("exit", () => {
		early_exit = true;
	});

	const active_port_content = await waitForFile(path.join(chrome_profile, "DevToolsActivePort"), 15000);
	if (early_exit) {
		throw new Error("chromium exited early: " + chrome_stderr.join(""));
	}

	const lines = active_port_content.split("\n");
	const port = parseInt(lines[0].trim(), 10);
	if (!port || Number.isNaN(port)) {
		throw new Error("invalid DevToolsActivePort content: " + active_port_content);
	}

	let page_target = null;
	const target_deadline = Date.now() + 10000;
	while (Date.now() < target_deadline) {
		try {
			const response = await fetch("http://127.0.0.1:" + port + "/json/list");
			if (response.ok) {
				const targets = await response.json();
				page_target = targets.find((target) => target.type === "page" && target.url && target.url.indexOf(app_url.split("#")[0]) === 0) || targets.find((target) => target.type === "page");
			}
		} catch (_) {}
		if (page_target && page_target.webSocketDebuggerUrl) {
			break;
		}
		await sleep(100);
	}

	if (!page_target || !page_target.webSocketDebuggerUrl) {
		throw new Error("could not find chromium page target");
	}

	const cdp = new CDP(page_target.webSocketDebuggerUrl);
	await cdp.connect();
	await cdp.send("Runtime.enable");
	await cdp.send("Page.enable");
	await cdp.send("Log.enable");

	await cdp.waitFor("document.readyState === 'complete'", 15000);

	// Wait for WASM boot and both repository rows.
	await cdp.waitFor("!!document.querySelector('table[data-name=\"repositories\"] tr[data-id=\"cookiengineer/project\"] button[data-action=\"fixremotes\"]')", 20000);
	await cdp.waitFor("!!document.querySelector('table[data-name=\"repositories\"] tr[data-id=\"unconfigured-owner/project-two\"]')", 20000);

	// An owner without settings must not expose Fix Remotes, and Pin must be gone.
	const unconfigured_fixremotes_count = await cdp.evaluate("document.querySelectorAll('table[data-name=\"repositories\"] tr[data-id=\"unconfigured-owner/project-two\"] button[data-action=\"fixremotes\"]').length");
	if (unconfigured_fixremotes_count !== 0) {
		throw new Error("unconfigured owner should not render a Fix Remotes button, found " + String(unconfigured_fixremotes_count));
	}
	const pin_button_count = await cdp.evaluate("document.querySelectorAll('table[data-name=\"repositories\"] button[data-action=\"pin\"]').length");
	if (pin_button_count !== 0) {
		throw new Error("Pin button should no longer be rendered, found " + String(pin_button_count));
	}

	const clicked = await cdp.evaluate("(() => { const row = document.querySelector('table[data-name=\"repositories\"] tr[data-id=\"cookiengineer/project\"]'); if (!row) return false; const button = row.querySelector('button[data-action=\"fixremotes\"]'); if (!button) return false; button.click(); return true; })()");
	if (!clicked) {
		throw new Error("could not click Fix Remotes button");
	}

	// Verify the Fix Remotes dialog is open in the DOM, visible, titled
	// correctly and shows the rendered owner remote templates.
	await cdp.waitFor("(() => { const dialog = document.querySelector('dialog'); if (!dialog) return false; return dialog.open === true && dialog.hasAttribute('open') && dialog.innerText.indexOf('Fix Remotes: cookiengineer/project') >= 0; })()", 10000);

	const dialog_state = await cdp.evaluate("(() => { const dialog = document.querySelector('dialog'); if (!dialog) return null; const rect = dialog.getBoundingClientRect(); const style = window.getComputedStyle(dialog); const rows = [...dialog.querySelectorAll('div[data-remote]')].map((row) => ({ name: row.getAttribute('data-remote'), url: (row.querySelector('input[data-field=\"url\"]') || {}).value || '' })); return { open: dialog.open, has_open: dialog.hasAttribute('open'), title: (dialog.querySelector('h3') || {}).innerText || '', fieldset: !!dialog.querySelector('fieldset[data-name=\"fix-remotes\"]'), rows, identity_select: !!dialog.querySelector('select[data-field=\"default-identity\"]'), width: rect.width, height: rect.height, display: style.display, visibility: style.visibility }; })()");
	if (!dialog_state || dialog_state.open !== true || dialog_state.has_open !== true) {
		throw new Error("Fix Remotes dialog is not open: " + JSON.stringify(dialog_state));
	}
	if (dialog_state.title.indexOf("Fix Remotes: cookiengineer/project") < 0) {
		throw new Error("unexpected Fix Remotes dialog title: " + JSON.stringify(dialog_state));
	}
	if (!dialog_state.fieldset || !dialog_state.rows || dialog_state.rows.length !== 2) {
		throw new Error("Fix Remotes dialog content is not populated: " + JSON.stringify(dialog_state));
	}
	const rendered_remotes = {};
	for (const row of dialog_state.rows) { rendered_remotes[row.name] = row.url; }
	if (rendered_remotes.origin !== "ssh://git@example.com/cookiengineer/project.git") {
		throw new Error("unexpected rendered origin URL: " + JSON.stringify(rendered_remotes));
	}
	if (rendered_remotes.github !== "git@github.com:cookiengineer/project") {
		throw new Error("unexpected rendered github URL: " + JSON.stringify(rendered_remotes));
	}
	if (dialog_state.identity_select) {
		throw new Error("Fix Remotes dialog must not expose identity fields");
	}
	if (dialog_state.display === "none" || dialog_state.visibility === "hidden" || dialog_state.width <= 0 || dialog_state.height <= 0) {
		throw new Error("Fix Remotes dialog is not visible: " + JSON.stringify(dialog_state));
	}

	const navigated = cdp.waitForEvent("Page.frameNavigated", 15000);
	const confirmed = await cdp.evaluate("(() => { const button = document.querySelector('dialog[open] footer button[data-action=\"confirm\"]'); if (!button) return false; button.click(); return true; })()");
	if (!confirmed) {
		throw new Error("could not click Fix Remotes confirm button");
	}

	// Confirming Fix Remotes applies the owner templates and reloads.
	await navigated;
	await cdp.waitFor("document.readyState === 'complete'", 15000);
	await cdp.waitFor("!!document.querySelector('table[data-name=\"repositories\"] tr[data-id=\"cookiengineer/project\"] button[data-action=\"fixremotes\"]')", 20000);

	// Now navigate to Settings and create an owner through the actual dialog.
	const settings_url = new URL("/settings.html", app_url).href;
	const settings_navigated = cdp.waitForEvent("Page.frameNavigated", 15000);
	await cdp.send("Page.navigate", { url: settings_url });
	await settings_navigated;
	await cdp.waitFor("document.readyState === 'complete'", 15000);
	// Wait for the async settings load to finish (Save button enabled).
	await cdp.waitFor("(() => { const button = document.querySelector('body > footer button[data-action=\"save\"]'); return !!button && button.disabled === false; })()", 20000);

	// Warnings component must be mounted inside the settings view.
	const warnings_mounted = await cdp.evaluate("!!document.querySelector('main section[data-name=\"settings\"] div[data-type=\"warnings\"]')");
	if (!warnings_mounted) {
		throw new Error("warnings component is not mounted inside the settings view");
	}

	const add_owner_clicked = await cdp.evaluate("(() => { const button = document.querySelector('body > footer button[data-action=\"add-owner\"]'); if (!button) return false; button.click(); return true; })()");
	if (!add_owner_clicked) {
		throw new Error("could not click the add-owner footer button");
	}

	// Ensure the dialog re-rendered (fieldset gets id=organization) and that
	// the organization-name input survived the Fieldset.Render pass.
	await cdp.waitFor("(() => { const dialog = document.querySelector('dialog'); if (!dialog || dialog.open !== true) return false; const fieldset = dialog.querySelector('fieldset#organization'); const input = dialog.querySelector('#organization-name'); return !!fieldset && !!input; })()", 10000);

	const owner_name_value = await cdp.evaluate("(() => { const input = document.querySelector('dialog[open] #organization-name'); if (!input) return null; input.value = 'new-owner'; input.dispatchEvent(new Event('change', { bubbles: true })); return input.value; })()");
	if (owner_name_value !== "new-owner") {
		throw new Error("could not set owner name input: " + String(owner_name_value));
	}

	const owner_confirm_clicked = await cdp.evaluate("(() => { const button = document.querySelector('dialog[open] footer button[data-action=\"confirm\"]'); if (!button) return false; button.click(); return true; })()");
	if (!owner_confirm_clicked) {
		throw new Error("could not click owner dialog confirm button");
	}

	// The new owner article must now exist in the main settings element tree.
	await cdp.waitFor("(() => { const article = document.querySelector('main section[data-name=\"settings\"] article[data-type=\"owner\"][data-name=\"new-owner\"]'); if (!article) return false; const rect = article.getBoundingClientRect(); return rect.width > 0 && rect.height > 0 && !document.querySelector('dialog[open]'); })()", 10000);

	const owner_dom_state = await cdp.evaluate("(() => { const article = document.querySelector('main section[data-name=\"settings\"] article[data-type=\"owner\"][data-name=\"new-owner\"]'); const rect = article.getBoundingClientRect(); return { exists: !!article, name: article.getAttribute('data-name'), sections: article.querySelectorAll('section').length, width: rect.width, height: rect.height, dialog_open: !!document.querySelector('dialog[open]') }; })()");
	if (!owner_dom_state || !owner_dom_state.exists || owner_dom_state.sections < 3 || owner_dom_state.width <= 0 || owner_dom_state.height <= 0) {
		throw new Error("new owner article is not visible/populated: " + JSON.stringify(owner_dom_state));
	}

	// Add a remote and verify live legend updates and provider URL autofill.
	const add_remote_clicked = await cdp.evaluate("(() => { const button = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] button[data-action=\"add-remote\"]'); if (!button) return false; button.click(); return true; })()");
	if (!add_remote_clicked) {
		throw new Error("could not click add-remote button");
	}
	await cdp.waitFor("document.querySelectorAll('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]').length === 1", 10000);

	// Entering github should update the legend and prefill the empty URL.
	const github_name_set = await cdp.evaluate("(() => { const fieldset = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); const input = fieldset.querySelector('input[data-field=\"name\"]'); input.value = 'github'; input.dispatchEvent(new Event('input', { bubbles: true })); return input.value; })()");
	if (github_name_set !== "github") {
		throw new Error("could not set remote name to github");
	}
	await cdp.waitFor("(() => { const fieldset = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); const legend = fieldset.querySelector('legend [data-field=\"legend-name\"]'); const url = fieldset.querySelector('input[data-field=\"url\"]'); return !!legend && legend.textContent.trim() === 'github' && !!url && url.value === 'git@github.com:{{owner}}/{{repo}}'; })()", 10000);

	const github_remote_state = await cdp.evaluate("(() => { const fieldset = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); return { legend: fieldset.querySelector('legend [data-field=\"legend-name\"]').textContent.trim(), url: fieldset.querySelector('input[data-field=\"url\"]').value, remove_button: !!fieldset.querySelector('legend button[data-action=\"remove-remote\"]') }; })()");

	// Changing the name to gitlab updates the legend and still-auto-filled URL.
	const gitlab_name_set = await cdp.evaluate("(() => { const fieldset = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); const input = fieldset.querySelector('input[data-field=\"name\"]'); input.value = 'gitlab'; input.dispatchEvent(new Event('input', { bubbles: true })); return input.value; })()");
	if (gitlab_name_set !== "gitlab") {
		throw new Error("could not set remote name to gitlab");
	}
	await cdp.waitFor("(() => { const fieldset = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); const legend = fieldset.querySelector('legend [data-field=\"legend-name\"]'); const url = fieldset.querySelector('input[data-field=\"url\"]'); return !!legend && legend.textContent.trim() === 'gitlab' && !!url && url.value === 'git@gitlab.com:{{owner}}/{{repo}}'; })()", 10000);

	// Manually editing the URL must prevent later name changes from overwriting it.
	const manual_url = "ssh://git@example.com/{{owner}}/{{repo}}.git";
	await cdp.evaluate("(() => { const fieldset = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); const url = fieldset.querySelector('input[data-field=\"url\"]'); url.value = '" + manual_url + "'; url.dispatchEvent(new Event('input', { bubbles: true })); const name = fieldset.querySelector('input[data-field=\"name\"]'); name.value = 'custom-remote'; name.dispatchEvent(new Event('input', { bubbles: true })); return true; })()");
	await cdp.waitFor("(() => { const fieldset = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); const legend = fieldset.querySelector('legend [data-field=\"legend-name\"]'); const url = fieldset.querySelector('input[data-field=\"url\"]'); return !!legend && legend.textContent.trim() === 'custom-remote' && !!url && url.value === '" + manual_url + "'; })()", 10000);

	// Add a second remote that keeps the github autofilled template for save.
	await cdp.evaluate("(() => { const button = document.querySelector('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] button[data-action=\"add-remote\"]'); button.click(); return true; })()");
	await cdp.waitFor("document.querySelectorAll('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]').length === 2", 10000);
	await cdp.evaluate("(() => { const fieldsets = document.querySelectorAll('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); const fieldset = fieldsets[1]; const name = fieldset.querySelector('input[data-field=\"name\"]'); name.value = 'github'; name.dispatchEvent(new Event('input', { bubbles: true })); return true; })()");
	await cdp.waitFor("(() => { const fieldsets = document.querySelectorAll('article[data-name=\"new-owner\"] section[data-type=\"remotes\"] fieldset[data-type=\"remote\"]'); const fieldset = fieldsets[1]; const legend = fieldset.querySelector('legend [data-field=\"legend-name\"]'); const url = fieldset.querySelector('input[data-field=\"url\"]'); return !!legend && legend.textContent.trim() === 'github' && !!url && url.value === 'git@github.com:{{owner}}/{{repo}}'; })()", 10000);

	// Save settings from the main footer and wait until the backend exposes it.
	const save_clicked = await cdp.evaluate("(() => { const button = document.querySelector('body > footer button[data-action=\"save\"]'); if (!button) return false; button.click(); return true; })()");
	if (!save_clicked) {
		throw new Error("could not click settings save button");
	}

	await cdp.waitFor("fetch('/api/settings').then(r => r.json()).then(d => !!(d.settings && d.settings.owners && d.settings.owners['new-owner']))", 15000);
	await cdp.waitFor("!!document.querySelector('main section[data-name=\"settings\"] article[data-type=\"owner\"][data-name=\"new-owner\"]')", 10000);

	if (cdp.exceptions.length > 0) {
		throw new Error("browser runtime exceptions: " + JSON.stringify(cdp.exceptions));
	}
	if (cdp.console_errors.length > 0) {
		throw new Error("browser console errors: " + JSON.stringify(cdp.console_errors));
	}

	console.log(JSON.stringify({ ok: true, app_url, chrome_profile: chrome_profile, dialog_state, owner_dom_state, github_remote_state }));
	cdp.close();

} catch (error) {
	console.error("browser smoke test failed:", error && error.stack ? error.stack : String(error));
	if (chrome_stderr.length > 0) {
		console.error("chromium stderr:", chrome_stderr.join(""));
	}
	process.exitCode = 1;
} finally {
	if (chrome && chrome.pid) {
		try {
			chrome.kill("SIGTERM");
		} catch (_) {}
		await new Promise((resolve) => {
			const timer = setTimeout(() => {
				try { chrome.kill("SIGKILL"); } catch (_) {}
				resolve();
			}, 1500);
			chrome.once("exit", () => {
				clearTimeout(timer);
				resolve();
			});
		});
	}
	cleanup();
}
