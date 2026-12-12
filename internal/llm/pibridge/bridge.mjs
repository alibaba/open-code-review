// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// One-shot bridge between the OCR CLI and Pi's model runtime. The process is
// started per request, reads a single JSON request from stdin, and writes a
// single JSON response to stdout. Nothing else may reach stdout: the Go caller
// parses it as one document and treats any other output as a bridge failure.

import { isContextOverflow } from "@earendil-works/pi-ai";
import { ModelRuntime } from "@earendil-works/pi-coding-agent";

const PROTOCOL_VERSION = 1;

// Pi reports malformed tool arguments through `argumentsError` while replacing
// the object with {}. Sending "!" makes the OCR side's JSON decode fail, which is
// where a tool call is refused; the original text stays in the native message.
const INVALID_ARGUMENTS = "!";

class BridgeError extends Error {
	constructor(code, message) {
		super(message);
		this.name = "BridgeError";
		this.code = code;
	}
}

function fail(code, message) {
	throw new BridgeError(code, message);
}

function networkAllowed() {
	return process.env.PI_OFFLINE === undefined;
}

function requireString(value, field) {
	if (typeof value !== "string" || value.length === 0) {
		fail("invalid_request", `the request is missing ${field}`);
	}
	return value;
}

function zeroUsage() {
	return {
		input: 0,
		output: 0,
		cacheRead: 0,
		cacheWrite: 0,
		totalTokens: 0,
	};
}

function parseArguments(raw) {
	let args;
	try {
		args = JSON.parse(raw);
	} catch {
		fail("invalid_request", "the conversation history contains invalid tool arguments");
	}
	if (args === null || typeof args !== "object" || Array.isArray(args)) {
		fail("invalid_request", "the conversation history contains invalid tool arguments");
	}
	return args;
}

function validNativeBlock(block) {
	if (!block || typeof block !== "object") return false;
	switch (block.type) {
		case "text":
			return typeof block.text === "string";
		case "thinking":
			return typeof block.thinking === "string" && (block.thinkingSignature === undefined || typeof block.thinkingSignature === "string");
		case "toolCall":
			return (
				typeof block.id === "string" &&
				typeof block.name === "string" &&
				block.arguments !== null &&
				typeof block.arguments === "object" &&
				!Array.isArray(block.arguments)
			);
		default:
			return false;
	}
}

function parseNative(raw, model) {
	if (typeof raw !== "string" || raw.length === 0) return undefined;
	let native;
	try {
		native = JSON.parse(raw);
	} catch {
		return undefined;
	}
	if (!native || native.role !== "assistant" || !Array.isArray(native.content)) {
		return undefined;
	}
	// Replay state only means something to the adapter that produced it. A
	// different provider, API, or model gets a rebuilt message instead.
	if (native.provider !== model.provider || native.api !== model.api || native.model !== model.id) {
		return undefined;
	}
	// The payload round-trips through OCR's session store, which is local but
	// not trusted to be well formed. Malformed replay state falls back to the
	// portable text/tool-call message instead of failing the request.
	if (native.stopReason !== "stop" && native.stopReason !== "length" && native.stopReason !== "toolUse") {
		return undefined;
	}
	if (!native.content.every(validNativeBlock)) {
		return undefined;
	}
	return native;
}

function syntheticAssistant(model, message) {
	const content = [];
	if (typeof message.reasoning === "string" && message.reasoning.length > 0) {
		content.push({ type: "thinking", thinking: message.reasoning });
	}
	if (typeof message.text === "string" && message.text.length > 0) {
		content.push({ type: "text", text: message.text });
	}
	const toolCalls = Array.isArray(message.toolCalls) ? message.toolCalls : [];
	for (const call of toolCalls) {
		content.push({
			type: "toolCall",
			id: call.id,
			name: call.name,
			arguments: parseArguments(call.arguments),
		});
	}
	// Most of these fields are not read back by provider adapters, but the
	// shared AssistantMessage shape requires them.
	return {
		role: "assistant",
		content,
		api: model.api,
		provider: model.provider,
		model: model.id,
		usage: zeroUsage(),
		stopReason: toolCalls.length > 0 ? "toolUse" : "stop",
		timestamp: Date.now(),
	};
}

function toolCallsAgree(native, portableCalls) {
	if (portableCalls.length === 0) return true;
	const nativeCalls = native.content.filter((block) => block.type === "toolCall");
	if (nativeCalls.length !== portableCalls.length) return false;
	return nativeCalls.every((call, index) => call.id === portableCalls[index].id && call.name === portableCalls[index].name);
}

function normalizeMessages(rawMessages, model) {
	const messages = [];
	const toolNames = new Map();
	let systemPrompt;
	for (const raw of rawMessages) {
		if (!raw || typeof raw !== "object") {
			fail("invalid_request", "the request contains an invalid message");
		}
		const text = typeof raw.text === "string" ? raw.text : "";
		switch (raw.role) {
			case "system":
				// Pi's Context has one systemPrompt and its message list has no
				// system role. Fold every system message into the prompt in
				// order so a multi-part OCR prompt (main rules plus a later
				// reminder) stays valid.
				systemPrompt = systemPrompt === undefined ? text : `${systemPrompt}\n\n${text}`;
				break;
			case "user":
				messages.push({ role: "user", content: text, timestamp: Date.now() });
				break;
			case "assistant": {
				const portableCalls = Array.isArray(raw.toolCalls) ? raw.toolCalls : [];
				const native = parseNative(raw.native, model);
				// Replay native state only while it still describes the same
				// portable tool calls; otherwise rebuild from the portable form
				// so tool results keep matching their calls.
				const assistant = native && toolCallsAgree(native, portableCalls) ? native : syntheticAssistant(model, raw);
				for (const call of portableCalls) {
					toolNames.set(call.id, call.name);
				}
				// A persisted turn may carry only native content, so register
				// its tool names too before the following results are matched.
				for (const block of assistant.content) {
					if (block.type === "toolCall") toolNames.set(block.id, block.name);
				}
				messages.push(assistant);
				break;
			}
			case "tool": {
				const id = raw.toolCallId;
				const name = toolNames.get(id);
				if (!name) {
					fail("invalid_request", "the request contains a tool result without a matching tool call");
				}
				messages.push({
					role: "toolResult",
					toolCallId: id,
					toolName: name,
					content: [{ type: "text", text }],
					isError: false,
					timestamp: Date.now(),
				});
				break;
			}
			default:
				fail("invalid_request", "the request contains an unsupported message role");
		}
	}
	return { systemPrompt, messages };
}

function mapStopReason(stopReason, hasToolCalls) {
	switch (stopReason) {
		case "toolUse":
			return "tool_calls";
		case "stop":
			return hasToolCalls ? "tool_calls" : "stop";
		case "length":
			return "length";
		default:
			return "error";
	}
}

function projectCompletion(message, model) {
	const text = [];
	const reasoning = [];
	const toolCalls = [];
	for (const block of Array.isArray(message.content) ? message.content : []) {
		if (!block || typeof block !== "object") continue;
		switch (block.type) {
			case "text":
				if (typeof block.text === "string") text.push(block.text);
				break;
			case "thinking":
				if (!block.redacted && typeof block.thinking === "string") reasoning.push(block.thinking);
				break;
			case "toolCall":
				toolCalls.push({
					id: block.id,
					name: block.name,
					arguments: block.argumentsError ? INVALID_ARGUMENTS : JSON.stringify(block.arguments ?? {}),
				});
				break;
			default:
				break;
		}
	}
	const stopReason = mapStopReason(message.stopReason, toolCalls.length > 0);
	if (stopReason === "error" || (message.stopReason === "toolUse" && toolCalls.length === 0)) {
		return undefined;
	}
	const usage = message.usage ?? zeroUsage();
	return {
		id: message.responseId ?? "",
		model: message.responseModel || message.model || model.id,
		text: text.join("\n"),
		reasoning: reasoning.join("\n"),
		toolCalls,
		stopReason,
		usage: {
			input: usage.input ?? 0,
			output: usage.output ?? 0,
			cacheRead: usage.cacheRead ?? 0,
			cacheWrite: usage.cacheWrite ?? 0,
			totalTokens: usage.totalTokens ?? 0,
		},
		native: message,
	};
}

function looksLikeAuthFailure(message) {
	return /api key|not configured|unauthorized|invalid.*(token|credential)|sign in|login required/i.test(message);
}

function failureForCompletion(message, model) {
	if (message.stopReason === "error") {
		if (isContextOverflow(message, model.contextWindow)) {
			return new BridgeError("invalid_request", "the context window was exceeded");
		}
		if (looksLikeAuthFailure(message.errorMessage ?? "")) {
			return new BridgeError("auth_required", "");
		}
		return new BridgeError("request_failed", "");
	}
	if (message.stopReason === "aborted") {
		return new BridgeError("request_failed", "the request was aborted");
	}
	return new BridgeError("request_failed", "");
}

async function refreshProvider(runtime, providerId, allowNetwork) {
	try {
		await runtime.refresh({ providers: [providerId], allowNetwork });
	} catch {
		// A refresh is a catalog hint, not a precondition: a matching model the
		// runtime already knows stays usable and the provider validates access.
	}
}

async function resolveModel(runtime, providerId, modelId) {
	await refreshProvider(runtime, providerId, false);
	const found = runtime.getModel(providerId, modelId);
	if (found) return found;
	if (!networkAllowed()) return undefined;
	await refreshProvider(runtime, providerId, true);
	return runtime.getModel(providerId, modelId);
}

function listProviders(runtime) {
	return runtime
		.getProviders()
		.map((provider) => ({
			id: provider.id,
			name: provider.name,
			apiKey: provider.auth?.apiKey !== undefined,
			oauth: provider.auth?.oauth !== undefined,
		}))
		.sort((a, b) => a.id.localeCompare(b.id));
}

async function listModels(runtime, request) {
	const providerId = requireString(request.provider, "a provider");
	if (!runtime.getProvider(providerId)) {
		fail("unknown_provider", "");
	}
	await refreshProvider(runtime, providerId, networkAllowed());
	return runtime
		.getModels(providerId)
		.map((model) => ({ id: model.id, name: model.name }))
		.sort((a, b) => a.id.localeCompare(b.id));
}

async function complete(runtime, request) {
	const providerId = requireString(request.provider, "a provider");
	const modelId = requireString(request.model, "a model");
	if (!runtime.getProvider(providerId)) {
		fail("unknown_provider", "");
	}
	const model = await resolveModel(runtime, providerId, modelId);
	if (!model) {
		fail("unknown_model", "");
	}
	const auth = await runtime.getAuth(model);
	if (!auth) {
		fail("auth_required", "");
	}

	const { systemPrompt, messages } = normalizeMessages(
		Array.isArray(request.messages) ? request.messages : [],
		model,
	);
	const context = { messages };
	if (systemPrompt !== undefined) context.systemPrompt = systemPrompt;
	const tools = (Array.isArray(request.tools) ? request.tools : []).map((tool) => ({
		name: tool.name,
		description: typeof tool.description === "string" ? tool.description : "",
		parameters: tool.parameters ?? { type: "object", properties: {} },
	}));
	if (tools.length > 0) context.tools = tools;

	const options = {};
	if (typeof request.temperature === "number") options.temperature = request.temperature;
	if (Number.isInteger(request.maxTokens) && request.maxTokens > 0) {
		options.maxTokens = model.maxTokens > 0 ? Math.min(request.maxTokens, model.maxTokens) : request.maxTokens;
	}
	if (typeof request.sessionId === "string" && request.sessionId.length > 0) {
		options.sessionId = request.sessionId;
	}
	if (typeof request.toolChoice === "string" && request.toolChoice.length > 0) {
		if (request.toolChoice !== "auto" && request.toolChoice !== "none") {
			fail("invalid_request", "the selected tool choice is not supported");
		}
		options.toolChoice = request.toolChoice;
	}

	const message = await runtime.completeSimple(model, context, options);
	const completion = projectCompletion(message, model);
	if (!completion) {
		throw failureForCompletion(message, model);
	}
	return completion;
}

function normalizeError(error) {
	if (error instanceof BridgeError) return error;
	const kind = typeof error?.code === "string" ? error.code : "";
	const name = error?.name ?? "";
	if (kind === "auth" || (name === "ModelsError" && /not configured/i.test(error?.message ?? ""))) {
		return new BridgeError("auth_required", "");
	}
	if (looksLikeAuthFailure(error?.message ?? "")) {
		return new BridgeError("auth_required", "");
	}
	return new BridgeError("request_failed", "");
}

function respond(payload) {
	process.stdout.write(`${JSON.stringify(payload)}\n`, () => process.exit(0));
}

async function readRequest() {
	let raw = "";
	// Stream stdin instead of readFileSync(0): Node puts a pipe's fd in
	// non-blocking mode, so a synchronous read can hit EAGAIN while the parent
	// is still writing a large request (tool results after the first round).
	try {
		for await (const chunk of process.stdin) {
			raw += chunk;
		}
	} catch {
		fail("invalid_request", "the request could not be read");
	}
	let request;
	try {
		request = JSON.parse(raw);
	} catch {
		fail("invalid_request", "the request is not valid JSON");
	}
	if (!request || request.version !== PROTOCOL_VERSION) {
		fail("invalid_request", "unsupported protocol version");
	}
	return request;
}

async function main() {
	const request = await readRequest();
	const runtime = await ModelRuntime.create({ refreshOnCreate: false });
	let response;
	switch (request.op) {
		case "providers":
			response = { providers: listProviders(runtime) };
			break;
		case "models":
			response = { models: await listModels(runtime, request) };
			break;
		case "complete":
			response = { completion: await complete(runtime, request) };
			break;
		default:
			fail("invalid_request", "unknown operation");
	}
	// A rotated OAuth token is written by a background task; let it finish so
	// the next process does not have to refresh again.
	await runtime.settleCredentialWrites?.();
	respond({ version: PROTOCOL_VERSION, ...response });
}

main().catch((error) => {
	const failure = normalizeError(error);
	respond({ version: PROTOCOL_VERSION, error: { code: failure.code, message: failure.message } });
});
