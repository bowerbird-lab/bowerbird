function getDefaults() {
  return {
    defaultAspectRatio: host.settings.get("defaultAspectRatio", "1:1") || "1:1",
    defaultResolution: host.settings.get("defaultResolution", "1K") || "1K",
    quality: host.settings.get("quality", "auto") || "auto",
    background: host.settings.get("background", "auto") || "auto",
    outputFormat: host.settings.get("outputFormat", "png") || "png",
  };
}

async function generateImage(params) {
  const prompt = String(params.prompt || "").trim();
  if (!prompt) {
    throw new Error("prompt is required");
  }
  const defs = getDefaults();
  const res = await host.ai.generateImage({
    providerId: String(params.providerId || params.provider_id || "").trim() || undefined,
    model: String(params.model || "").trim() || undefined,
    prompt,
    aspectRatio: String(params.aspectRatio || params.aspect_ratio || defs.defaultAspectRatio).trim(),
    resolution: String(params.resolution || defs.defaultResolution).trim(),
    quality: String(params.quality || defs.quality).trim(),
    background: String(params.background || defs.background).trim(),
    outputFormat: String(params.outputFormat || defs.outputFormat).trim(),
    referenceItemIds: Array.isArray(params.referenceItemIds) ? params.referenceItemIds : undefined,
    saveToLibrary: true,
    name: String(params.name || "").trim() || undefined,
  });
  return {
    ok: true,
    itemId: res.itemId,
    item: res.item,
    model: res.model,
    providerId: res.providerId,
  };
}

function getConfigSummary() {
  const imageModels = host.ai.listModels({ capability: "image" });
  const videoModels = host.ai.listModels({ capability: "video" });
  const imgList = imageModels.models || [];
  const vidList = videoModels.models || [];
  const defs = imageModels.defaults || {};
  const activeModel = defs.image || (imgList[0] ? imgList[0].ref : "");
  const activeVideoModel = defs.video || (vidList[0] ? vidList[0].ref : "");
  return {
    configured: imgList.length > 0 || vidList.length > 0,
    model: activeModel,
    videoModel: activeVideoModel,
    imageModels: imgList,
    videoModels: vidList,
    defaults: defs,
    preferences: getDefaults(),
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
