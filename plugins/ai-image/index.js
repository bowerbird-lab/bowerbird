function resolveConfig() {
  const legacy = (host.library && host.library.getLegacyAIImageSettings ? host.library.getLegacyAIImageSettings() : {}) || {};
  const get = (key, legacyKey, fallback = "") => {
    const v = host.settings.get(key, "").trim();
    if (v) return v;
    const lv = legacy[legacyKey];
    if (typeof lv === "string" && lv.trim()) return lv.trim();
    return fallback;
  };
  return {
    apiFormat: get("apiFormat", "apiFormat", "auto"),
    baseUrl: get("baseUrl", "baseUrl", "https://api.openai.com/v1").replace(/\/+$/, ""),
    apiKey: get("apiKey", "apiKey", ""),
    model: get("model", "model", "gpt-image-1"),
    defaultAspectRatio: get("defaultAspectRatio", "defaultAspectRatio", "1:1"),
    defaultResolution: get("defaultResolution", "defaultResolution", "1K"),
    quality: get("quality", "quality", "auto"),
    background: get("background", "background", "auto"),
    outputFormat: get("outputFormat", "outputFormat", "png"),
    videoModel: get("videoModel", "videoModel", ""),
  };
}

function resolveSize(aspectRatio) {
  switch (String(aspectRatio || "1:1").trim()) {
    case "16:9":
    case "3:2":
      return "1536x1024";
    case "9:16":
    case "2:3":
      return "1024x1536";
    default:
      return "1024x1024";
  }
}

async function generateImage(params) {
  const cfg = resolveConfig();
  const prompt = String(params.prompt || "").trim();
  if (!prompt) {
    throw new Error("prompt is required");
  }
  if (!cfg.apiKey) {
    throw new Error("AI Image API Key is not configured in Settings -> Plugins -> AI Image & Video Generation");
  }

  const model = String(params.model || cfg.model || "gpt-image-1").trim();
  const aspectRatio = String(params.aspectRatio || params.aspect_ratio || cfg.defaultAspectRatio || "1:1").trim();
  const useGemini =
    cfg.apiFormat === "gemini" ||
    (cfg.apiFormat === "auto" && (cfg.baseUrl.includes("googleapis.com") || model.toLowerCase().includes("gemini")));

  let b64 = "";
  let ext = cfg.outputFormat || "png";

  if (useGemini) {
    const url = `${cfg.baseUrl}/models/${encodeURIComponent(model)}:generateContent?key=${encodeURIComponent(cfg.apiKey)}`;
    const resp = await fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        contents: [{ parts: [{ text: prompt }] }],
        generationConfig: { responseModalities: ["IMAGE"] },
      }),
    });
    if (!resp.ok) {
      throw new Error(`Gemini API error ${resp.status}: ${await resp.text()}`);
    }
    const json = await resp.json();
    const parts = (json.candidates && json.candidates[0] && json.candidates[0].content && json.candidates[0].content.parts) || [];
    for (const part of parts) {
      if (part.inlineData && part.inlineData.data) {
        b64 = part.inlineData.data;
        if (part.inlineData.mimeType && part.inlineData.mimeType.includes("jpeg")) ext = "jpg";
        else if (part.inlineData.mimeType && part.inlineData.mimeType.includes("webp")) ext = "webp";
        break;
      }
    }
  } else {
    const url = `${cfg.baseUrl}/images/generations`;
    const body = {
      model,
      prompt,
      size: resolveSize(aspectRatio),
      response_format: "b64_json",
    };
    const resp = await fetch(url, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${cfg.apiKey}`,
      },
      body: JSON.stringify(body),
    });
    if (!resp.ok) {
      throw new Error(`Image API error ${resp.status}: ${await resp.text()}`);
    }
    const json = await resp.json();
    const first = json.data && json.data[0];
    if (first && first.b64_json) {
      b64 = first.b64_json;
    }
  }

  if (!b64) {
    throw new Error("Provider returned no image data");
  }

  const filename = `ai-${Date.now()}.${ext}`;
  const item = host.library.importItem({
    base64: b64,
    filename,
    name: String(params.name || prompt.slice(0, 48)).trim(),
    prompt,
    tags: ["ai-generated"],
  });

  return {
    ok: true,
    itemId: item.id,
    item,
  };
}

function getConfigSummary() {
  const cfg = resolveConfig();
  return {
    configured: Boolean(cfg.apiKey),
    apiFormat: cfg.apiFormat,
    baseUrl: cfg.baseUrl,
    model: cfg.model,
    defaultAspectRatio: cfg.defaultAspectRatio,
    defaultResolution: cfg.defaultResolution,
    quality: cfg.quality,
    videoModel: cfg.videoModel,
  };
}

export async function service({ method, arguments: args }) {
  const params = args || {};
  if (method === "getConfig") {
    return getConfigSummary();
  }
  if (method === "generateImage") {
    return await generateImage(params);
  }
  throw new Error("unknown service method: " + method);
}

export async function mcpTool({ name, arguments: args }) {
  const params = args || {};
  if (name === "ai_image_config") {
    return { content: [{ type: "text", text: JSON.stringify(getConfigSummary()) }] };
  }
  if (name === "ai_generate_image") {
    const res = await generateImage(params);
    return { content: [{ type: "text", text: JSON.stringify(res) }] };
  }
  return { isError: true, error: "unknown tool: " + name };
}

export function settingOptions() {
  return [];
}
