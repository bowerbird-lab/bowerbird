export function mount(ctx) {
  const state = {
    prompt: "",
    aspectRatio: ctx.settings.get("defaultAspectRatio", "1:1") || "1:1",
    resolution: ctx.settings.get("defaultResolution", "1K") || "1K",
    models: [],
    selectedModel: "",
    busy: false,
    status: "",
    history: [],
    aiRev: -1,
  };

  function reloadModels() {
    if (!ctx.ai || !ctx.ai.listModels) return;
    try {
      const res = ctx.ai.listModels({ capability: "image" }) || {};
      let list = Array.isArray(res.models) ? res.models : [];
      if (list.length === 0) {
        const all = ctx.ai.listModels({}) || {};
        list = Array.isArray(all.models) ? all.models : [];
      }
      state.models = list;
      const defRef = (res.defaults && res.defaults.image) || "";
      const exists = list.some((m) => m.ref === state.selectedModel);
      if (!exists) {
        const defMatch = list.find((m) => m.ref === defRef || m.modelId === defRef);
        state.selectedModel = defMatch ? defMatch.ref : list[0] ? list[0].ref : "";
      }
    } catch (err) {
      state.status = String(err);
    }
  }

  function renderUI() {
    const historyCards = state.history.map((entry) => ({
      type: "card",
      padding: 10,
      gap: 6,
      width: 240,
      children: [
        { type: "text", text: entry.name || entry.itemId, fontSize: 12, weight: "semibold" },
        { type: "text", text: entry.prompt, fontSize: 11, tone: "muted" },
        {
          type: "row",
          gap: 4,
          children: [
            { type: "badge", text: entry.aspectRatio, tone: "accent" },
            ...(entry.model ? [{ type: "badge", text: entry.model }] : []),
          ],
        },
      ],
    }));

    const modelOptions = state.models.map((m) => ({
      value: m.ref,
      label: `${m.providerName} · ${m.name}`,
    }));

    ctx.ui.render({
      type: "window",
      padding: 16,
      gap: 12,
      children: [
        {
          type: "row",
          align: "between",
          gap: 8,
          children: [
            {
              type: "row",
              gap: 8,
              children: [
                { type: "text", text: "AI Image Studio", fontSize: 16, weight: "bold" },
                { type: "badge", text: state.selectedModel || "Unconfigured", tone: "accent" },
              ],
            },
            {
              type: "row",
              gap: 6,
              children: [
                ...(modelOptions.length > 0
                  ? [
                      {
                        type: "select",
                        actionId: "model-select",
                        value: state.selectedModel,
                        width: 220,
                        options: modelOptions,
                      },
                    ]
                  : []),
                {
                  type: "select",
                  actionId: "aspect-select",
                  value: state.aspectRatio,
                  width: 96,
                  options: [
                    { value: "1:1", label: "1:1" },
                    { value: "16:9", label: "16:9" },
                    { value: "9:16", label: "9:16" },
                    { value: "4:3", label: "4:3" },
                    { value: "3:4", label: "3:4" },
                    { value: "3:2", label: "3:2" },
                  ],
                },
                {
                  type: "select",
                  actionId: "res-select",
                  value: state.resolution,
                  width: 80,
                  options: [
                    { value: "1K", label: "1K" },
                    { value: "2K", label: "2K" },
                    { value: "4K", label: "4K" },
                  ],
                },
              ],
            },
          ],
        },
        {
          type: "row",
          gap: 8,
          children: [
            {
              type: "input",
              actionId: "prompt-input",
              value: state.prompt,
              placeholder: "Describe the image to generate and save into your library...",
              flexGrow: 1,
            },
            {
              type: "button",
              text: state.busy ? "Generating..." : "Generate",
              actionId: "run-generate",
              variant: "primary",
              disabled: state.busy,
            },
          ],
        },
        ...(state.status ? [{ type: "text", text: state.status, fontSize: 12, tone: "muted" }] : []),
        {
          type: "scroll",
          flexGrow: 1,
          children: [
            historyCards.length > 0
              ? { type: "row", gap: 10, wrap: true, children: historyCards }
              : {
                  type: "card",
                  padding: 20,
                  children: [
                    {
                      type: "text",
                      text: "Register AI Providers and image models in Settings -> AI Providers, then generate directly into your library here.",
                      fontSize: 12.5,
                      tone: "muted",
                    },
                  ],
                },
          ],
        },
      ],
    });
  }

  reloadModels();
  renderUI();

  return {
    async onEvent(ev) {
      if (ev.type === "appStateChanged" && ev.state) {
        const rev = Number(ev.state.aiProvidersRev ?? -1);
        if (rev !== state.aiRev) {
          state.aiRev = rev;
          reloadModels();
          renderUI();
        }
        return;
      }
      if (ev.type !== "action") return;
      if (ev.actionId === "prompt-input") {
        state.prompt = String(ev.value ?? "");
      } else if (ev.actionId === "model-select") {
        state.selectedModel = String(ev.value || "");
        renderUI();
      } else if (ev.actionId === "aspect-select") {
        state.aspectRatio = String(ev.value || "1:1");
        renderUI();
      } else if (ev.actionId === "res-select") {
        state.resolution = String(ev.value || "1K");
        renderUI();
      } else if (ev.actionId === "run-generate") {
        const prompt = state.prompt.trim();
        if (!prompt) {
          state.status = "Enter a prompt first";
          renderUI();
          return;
        }
        if (!state.selectedModel) {
          reloadModels();
        }
        state.busy = true;
        state.status = "Generating image...";
        renderUI();
        try {
          const res = await ctx.ai.generateImage({
            model: state.selectedModel || undefined,
            prompt,
            aspectRatio: state.aspectRatio,
            resolution: state.resolution,
            saveToLibrary: true,
          });
          if (res && res.itemId) {
            state.history.unshift({
              itemId: res.itemId,
              name: (res.item && res.item.name) || prompt.slice(0, 32),
              prompt,
              aspectRatio: state.aspectRatio,
              model: res.model,
            });
            state.prompt = "";
            state.status = `Saved generated image to library (${res.itemId})`;
          }
        } catch (err) {
          state.status = String(err);
        } finally {
          state.busy = false;
          renderUI();
        }
      }
    },
  };
}
