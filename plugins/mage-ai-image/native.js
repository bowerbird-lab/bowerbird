const DEFAULT_MODELS = [
  "flux2",
  "gpt_image_2",
  "mango",
  "nano_banana_v2",
  "seedream",
  "guava",
  "minimax_h3_image",
];

const RATIO_OPTIONS = [
  { value: "", label: "自动比例" },
  { value: "1:1", label: "1:1" },
  { value: "16:9", label: "16:9" },
  { value: "9:16", label: "9:16" },
  { value: "4:3", label: "4:3" },
  { value: "3:4", label: "3:4" },
  { value: "3:2", label: "3:2" },
  { value: "2:3", label: "2:3" },
];

const MAX_HISTORY = 8;
const MAX_INLINE_DATA_URI_BYTES = 256 * 1024;
const B64_CHARS = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

/** @param {Uint8Array} bytes */
function bytesToBase64(bytes) {
  const parts = [];
  const n = bytes.length;
  for (let i = 0; i < n; i += 3) {
    const b0 = bytes[i];
    const b1 = i + 1 < n ? bytes[i + 1] : 0;
    const b2 = i + 2 < n ? bytes[i + 2] : 0;
    const trip = (b0 << 16) | (b1 << 8) | b2;
    parts.push(
      B64_CHARS[(trip >> 18) & 63],
      B64_CHARS[(trip >> 12) & 63],
      i + 1 < n ? B64_CHARS[(trip >> 6) & 63] : "=",
      i + 2 < n ? B64_CHARS[trip & 63] : "=",
    );
  }
  return parts.join("");
}

/** @param {number} ms */
function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

/** @param {any} ctx */
export async function mount(ctx) {
  const item = ctx.assets.current();
  const apiKey = String(ctx.settings.get("apiKey", "") || "").trim();
  const configuredModel = String(ctx.settings.get("defaultArchitecture", "") || "").trim();

  /** @type {any} */
  const state = {
    models: DEFAULT_MODELS.map((id) => ({ id, name: id, modelId: "" })),
    model: configuredModel || DEFAULT_MODELS[0],
    architecture: "",
    modelId: "",
    ratio: "",
    seed: "",
    prompt: "",
    balance: "",
    status: apiKey ? "就绪" : "请先在插件设置中填写 Mage API Key。",
    running: false,
    cancelled: false,
    request: null,
    result: null,
    history: [],
    activeHistoryId: "",
  };

  if (configuredModel && !state.models.some((/** @type {any} */ m) => m.id === configuredModel)) {
    state.models.unshift({ id: configuredModel, name: configuredModel, modelId: "" });
  }

  /** @param {Record<string, string>} [extra] */
  function authHeaders(extra = {}) {
    return { Authorization: `Bearer ${apiKey}`, ...extra };
  }

  /**
   * @param {string} url
   * @param {string} [method]
   * @param {any} [body]
   * @param {Record<string, string>} [headers]
   */
  async function apiRequest(url, method = "GET", body = undefined, headers = {}) {
    const res = await fetch(url, {
      method,
      headers,
      body,
    });
    const buf = new Uint8Array(await res.arrayBuffer());
    const contentType = res.headers?.get?.("content-type") || "application/octet-stream";
    if (!res.ok) {
      let msg = new TextDecoder().decode(buf);
      try {
        const parsed = JSON.parse(msg);
        msg = parsed.error?.message || parsed.error || msg;
      } catch {}
      throw new Error(`Mage API (${res.status}): ${msg || "请求失败"}`);
    }
    return {
      bytes: buf,
      contentType,
      json() {
        return JSON.parse(new TextDecoder().decode(buf));
      },
    };
  }

  function historyKey() {
    return item && item.id ? `mage_history:${item.id}` : "";
  }

  async function loadHistory() {
    const key = historyKey();
    if (!key || !ctx.storage) return;
    try {
      const raw = await ctx.storage.get(key);
      if (!raw) return;
      const parsed = JSON.parse(raw);
      if (Array.isArray(parsed)) {
        state.history = parsed.slice(0, MAX_HISTORY);
      }
    } catch {}
  }

  async function saveHistory() {
    const key = historyKey();
    if (!key || !ctx.storage) return;
    try {
      const serializable = state.history.slice(0, MAX_HISTORY).map((/** @type {any} */ entry) => ({
        id: entry.id,
        prompt: entry.prompt,
        architecture: entry.architecture,
        modelId: entry.modelId,
        ratio: entry.ratio,
        seed: entry.seed,
        contentType: entry.contentType,
        createdAt: entry.createdAt,
      }));
      await ctx.storage.set(key, JSON.stringify(serializable));
    } catch {}
  }

  function renderUI() {
    const hasSource = Boolean(item && item.filePath);
    const hasResult = Boolean(state.result && state.result.bytes);
    const modelOptions = state.models.map((/** @type {any} */ m) => ({
      value: m.id,
      label: m.name && m.name !== m.id ? `${m.name} (${m.id})` : m.id,
    }));

    const historyNodes = state.history.length
      ? state.history.map((/** @type {any} */ entry) => ({
          type: "card",
          actionId: `history:${entry.id}`,
          active: entry.id === state.activeHistoryId,
          padding: 8,
          gap: 4,
          width: 220,
          children: [
            {
              type: "text",
              text: entry.prompt ? String(entry.prompt).slice(0, 48) : "(无提示词)",
              fontSize: 12,
              weight: "medium",
            },
            {
              type: "text",
              text: `${entry.architecture || ""} · ${new Date(entry.createdAt || Date.now()).toLocaleTimeString()}`,
              fontSize: 10,
              tone: "muted",
            },
          ],
        }))
      : [
          {
            type: "text",
            text: "当前素材暂无生成历史",
            fontSize: 12,
            tone: "faint",
          },
        ];

    ctx.ui.render({
      type: "window",
      padding: 16,
      gap: 12,
      children: [
        {
          type: "row",
          align: "between",
          gap: 12,
          children: [
            {
              type: "row",
              gap: 8,
              children: [
                { type: "text", text: "Mage AI Image Studio", fontSize: 15, weight: "semibold" },
                ...(state.balance ? [{ type: "badge", text: state.balance }] : []),
              ],
            },
            { type: "text", text: state.status, fontSize: 12, tone: "muted" },
          ],
        },
        {
          type: "row",
          align: "stretch",
          gap: 12,
          flexGrow: 1,
          children: [
            {
              type: "card",
              width: 320,
              padding: 12,
              gap: 10,
              children: [
                {
                  type: "scroll",
                  gap: 10,
                  flexGrow: 1,
                  children: [
                    { type: "text", text: "模型", fontSize: 12, weight: "medium", tone: "muted" },
                    {
                      type: "select",
                      actionId: "model",
                      value: state.model,
                      options: modelOptions,
                      width: 292,
                      disabled: state.running,
                    },
                    { type: "text", text: "修改提示词", fontSize: 12, weight: "medium", tone: "muted" },
                    {
                      type: "textarea",
                      actionId: "prompt",
                      value: state.prompt,
                      placeholder: "描述你想要对图片做的修改...",
                      height: 104,
                    },
                    { type: "text", text: "画面比例", fontSize: 12, weight: "medium", tone: "muted" },
                    {
                      type: "select",
                      actionId: "ratio",
                      value: state.ratio,
                      options: RATIO_OPTIONS,
                      width: 292,
                      disabled: state.running,
                    },
                    { type: "text", text: "自定义架构 ID（可选）", fontSize: 12, weight: "medium", tone: "muted" },
                    {
                      type: "input",
                      actionId: "architecture",
                      value: state.architecture,
                      placeholder: "留空则使用上方所选模型",
                    },
                    { type: "text", text: "自定义 Model ID（可选）", fontSize: 12, weight: "medium", tone: "muted" },
                    {
                      type: "input",
                      actionId: "modelId",
                      value: state.modelId,
                      placeholder: "可选 model_id",
                    },
                    { type: "text", text: "Seed（可选）", fontSize: 12, weight: "medium", tone: "muted" },
                    {
                      type: "input",
                      actionId: "seed",
                      value: state.seed,
                      placeholder: "随机种子数字",
                    },
                  ],
                },
                { type: "divider" },
                {
                  type: "row",
                  gap: 8,
                  children: [
                    {
                      type: "button",
                      actionId: "run",
                      text: state.running ? "生成中..." : "开始生成",
                      variant: "primary",
                      disabled: state.running,
                      flexGrow: 1,
                    },
                    {
                      type: "button",
                      actionId: "cancel",
                      text: "取消",
                      variant: "secondary",
                      disabled: !state.running,
                    },
                  ],
                },
                {
                  type: "row",
                  gap: 6,
                  wrap: true,
                  children: [
                    {
                      type: "button",
                      actionId: "save:create",
                      text: "另存为新图",
                      variant: "secondary",
                      disabled: !hasResult || state.running,
                    },
                    {
                      type: "button",
                      actionId: "save:page",
                      text: "存为关联页",
                      variant: "secondary",
                      disabled: !hasResult || state.running,
                    },
                    {
                      type: "button",
                      actionId: "save:replace",
                      text: "替换原图",
                      variant: "ghost",
                      disabled: !hasResult || state.running,
                    },
                  ],
                },
              ],
            },
            {
              type: "column",
              flexGrow: 1,
              gap: 12,
              children: [
                {
                  type: "row",
                  align: "stretch",
                  gap: 12,
                  flexGrow: 1,
                  children: [
                    {
                      type: "card",
                      flexGrow: 1,
                      padding: 12,
                      gap: 8,
                      children: [
                        {
                          type: "row",
                          align: "between",
                          children: [
                            { type: "text", text: "原图", fontSize: 12, weight: "semibold" },
                            {
                              type: "text",
                              text: item?.name || item?.filename || "未选择素材",
                              fontSize: 11,
                              tone: "muted",
                            },
                          ],
                        },
                        hasSource
                          ? { type: "image", src: item.filePath, fit: "contain", flexGrow: 1, radius: 8 }
                          : { type: "text", text: "请先在主界面选择一张图片。", fontSize: 12, tone: "faint" },
                      ],
                    },
                    {
                      type: "card",
                      flexGrow: 1,
                      padding: 12,
                      gap: 8,
                      children: [
                        { type: "text", text: "生成结果", fontSize: 12, weight: "semibold" },
                        hasResult
                          ? { type: "image", src: "image:result", fit: "contain", flexGrow: 1, radius: 8 }
                          : { type: "text", text: "点击“开始生成”后在此预览结果。", fontSize: 12, tone: "faint" },
                      ],
                    },
                  ],
                },
                {
                  type: "card",
                  padding: 12,
                  gap: 8,
                  height: 148,
                  children: [
                    {
                      type: "row",
                      align: "between",
                      children: [
                        { type: "text", text: `生成历史 (${state.history.length})`, fontSize: 12, weight: "semibold" },
                        {
                          type: "button",
                          actionId: "clearHistory",
                          text: "清空历史",
                          variant: "ghost",
                          disabled: state.history.length === 0,
                        },
                      ],
                    },
                    {
                      type: "scroll",
                      gap: 8,
                      children: [
                        {
                          type: "row",
                          gap: 8,
                          wrap: true,
                          children: historyNodes,
                        },
                      ],
                    },
                  ],
                },
              ],
            },
          ],
        },
      ],
    });
  }

  async function loadModelsAndBalance() {
    if (!apiKey) return;
    try {
      const data = (await apiRequest("https://api.mage.space/v1/architectures", "GET", undefined, authHeaders())).json();
      const list = (data.architectures || [])
        .filter((/** @type {any} */ x) => x && x.type === "image" && x.id && x.image_inputs?.references?.field)
        .map((/** @type {any} */ x) => ({
          id: String(x.id),
          name: String(x.name || x.id),
          modelId: String(x.base_config?.model_id || ""),
        }));
      if (list.length) {
        state.models = list;
        if (configuredModel && !state.models.some((/** @type {any} */ m) => m.id === configuredModel)) {
          state.models.unshift({ id: configuredModel, name: configuredModel, modelId: "" });
        }
        if (!state.models.some((/** @type {any} */ m) => m.id === state.model)) {
          state.model = state.models[0].id;
        }
      }
    } catch (e) {
      state.status = `模型列表加载失败，使用内置列表：${e instanceof Error ? e.message : String(e)}`;
    }
    try {
      const account = (await apiRequest("https://api.mage.space/v1/account", "GET", undefined, authHeaders())).json();
      const gems = account.gems ?? account.gems_balance ?? account.balance ?? account.billing?.gems;
      if (typeof gems === "number") {
        state.balance = `${gems} Gems`;
      }
    } catch {}
    renderUI();
  }

  async function prepareImageInput() {
    const raw = await ctx.assets.readBytes();
    const bytes = new Uint8Array(raw);
    const mime = item?.mimeType || "image/png";
    if (bytes.length <= MAX_INLINE_DATA_URI_BYTES) {
      return `data:${mime};base64,${bytesToBase64(bytes)}`;
    }
    state.status = "正在申请上传地址…";
    renderUI();
    const ticket = (
      await apiRequest(
        "https://api.mage.space/v1/uploads",
        "POST",
        JSON.stringify({ content_type: mime }),
        authHeaders({ "Content-Type": "application/json" }),
      )
    ).json();
    await apiRequest(ticket.upload_url, ticket.method || "PUT", bytes, ticket.headers || {});
    return ticket.url;
  }

  async function runGenerate() {
    if (state.running) return;
    if (!apiKey) {
      state.status = "请先在插件设置中填写 Mage API Key。";
      renderUI();
      return;
    }
    if (!item || !item.filePath) {
      state.status = "请先在主界面选择图片，然后重新打开窗口。";
      renderUI();
      return;
    }
    const prompt = state.prompt.trim();
    if (!prompt) {
      state.status = "请输入修改提示词。";
      renderUI();
      return;
    }
    const arch = state.architecture.trim() || state.model;
    if (!arch) {
      state.status = "请选择模型或输入架构 ID。";
      renderUI();
      return;
    }

    state.running = true;
    state.cancelled = false;
    state.request = null;
    state.status = "正在准备图片…";
    renderUI();

    try {
      const image = await prepareImageInput();
      if (state.cancelled) return;

      /** @type {Record<string, any>} */
      const body = { prompt, image };
      const selectedModel = state.models.find((/** @type {any} */ m) => m.id === state.model);
      const modelId = state.modelId.trim() || (!state.architecture.trim() ? selectedModel?.modelId || "" : "");
      if (modelId) body.model_id = modelId;
      if (state.ratio) body.aspect_ratio = state.ratio;
      if (state.seed.trim()) body.seed = Number(state.seed.trim());

      state.status = "正在提交任务…";
      renderUI();

      let task = (
        await apiRequest(
          `https://api.mage.space/v1/${encodeURIComponent(arch)}/generate`,
          "POST",
          JSON.stringify(body),
          authHeaders({
            "Content-Type": "application/json",
            "Idempotency-Key": `bb-${Date.now()}-${Math.random().toString(36).slice(2)}`,
          }),
        )
      ).json();
      state.request = task;

      const deadline = Date.now() + 300000;
      while (!["completed", "failed", "cancelled"].includes(task.status)) {
        if (state.cancelled) return;
        if (Date.now() > deadline) throw new Error("生成超时，请稍后重试。");
        state.status = `生成状态：${task.status}`;
        renderUI();
        await sleep(2500);
        if (state.cancelled) return;
        task = (await apiRequest(task.status_url, "GET", undefined, authHeaders())).json();
        state.request = task;
      }

      if (task.status !== "completed") {
        throw new Error(task.error?.message || `任务${task.status}`);
      }
      if (!task.result?.url) {
        throw new Error("响应中没有结果图片。");
      }

      state.status = "正在下载结果…";
      renderUI();
      const result = await apiRequest(task.result.url);
      if (state.cancelled) return;

      state.result = result;
      ctx.ui.setImage("result", result.bytes);

      const entry = {
        id: `hist-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
        prompt,
        architecture: arch,
        modelId,
        ratio: state.ratio,
        seed: state.seed.trim(),
        contentType: result.contentType || "image/png",
        bytes: result.bytes,
        createdAt: Date.now(),
      };
      state.activeHistoryId = entry.id;
      state.history = [entry, ...state.history].slice(0, MAX_HISTORY);
      await saveHistory();

      state.status = `完成${task.billing?.gems_charged ? `，消耗 ${task.billing.gems_charged} Gems` : ""}`;
    } catch (e) {
      if (!state.cancelled) {
        state.status = e instanceof Error ? e.message : String(e);
      }
    } finally {
      state.running = false;
      renderUI();
    }
  }

  /** @param {"create" | "page" | "replace"} mode */
  async function saveResult(mode) {
    if (!state.result || !state.result.bytes || !ctx.assets.save) return;
    try {
      state.status = "正在保存…";
      renderUI();
      const ct = String(state.result.contentType || "").split(";")[0].trim();
      const ext = ct === "image/jpeg" ? "jpg" : ct === "image/webp" ? "webp" : "png";
      await ctx.assets.save({
        mode,
        filename: `mage-result.${ext}`,
        bytes: state.result.bytes,
        prompt: state.prompt,
      });
      state.status = "保存成功。";
    } catch (e) {
      state.status = `保存失败：${e instanceof Error ? e.message : String(e)}`;
    }
    renderUI();
  }

  await loadHistory();
  renderUI();
  loadModelsAndBalance();

  return {
    /** @param {any} ev */
    async onEvent(ev) {
      if (!ev || ev.type !== "action") return;
      const id = String(ev.actionId || "");
      switch (id) {
        case "model":
          state.model = String(ev.value || "");
          renderUI();
          return;
        case "prompt":
          state.prompt = String(ev.value ?? "");
          return;
        case "ratio":
          state.ratio = String(ev.value || "");
          renderUI();
          return;
        case "architecture":
          state.architecture = String(ev.value ?? "");
          return;
        case "modelId":
          state.modelId = String(ev.value ?? "");
          return;
        case "seed":
          state.seed = String(ev.value ?? "");
          return;
        case "run":
          await runGenerate();
          return;
        case "cancel":
          state.cancelled = true;
          state.status = "已取消";
          renderUI();
          if (state.request?.cancel_url) {
            try {
              await apiRequest(state.request.cancel_url, "POST", "", authHeaders());
            } catch {}
          }
          return;
        case "save:create":
          await saveResult("create");
          return;
        case "save:page":
          await saveResult("page");
          return;
        case "save:replace":
          await saveResult("replace");
          return;
        case "clearHistory":
          state.history = [];
          state.activeHistoryId = "";
          await saveHistory();
          renderUI();
          return;
      }
      if (id.startsWith("history:")) {
        const hid = id.slice(8);
        const found = state.history.find((/** @type {any} */ h) => h.id === hid);
        if (!found) return;
        state.activeHistoryId = found.id;
        if (found.prompt) state.prompt = found.prompt;
        if (found.architecture) {
          if (state.models.some((/** @type {any} */ m) => m.id === found.architecture)) {
            state.model = found.architecture;
            state.architecture = "";
          } else {
            state.architecture = found.architecture;
          }
        }
        if (found.bytes instanceof Uint8Array && found.bytes.length > 0) {
          state.result = { bytes: found.bytes, contentType: found.contentType || "image/png" };
          ctx.ui.setImage("result", found.bytes);
        }
        renderUI();
      }
    },
    onUnmount() {
      state.cancelled = true;
      state.result = null;
      for (const h of state.history) {
        h.bytes = null;
      }
      ctx.ui.clear();
    },
  };
}
