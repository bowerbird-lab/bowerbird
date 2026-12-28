export function mount(ctx) {
  const state = {
    prompt: "",
    aspectRatio: ctx.settings.get("defaultAspectRatio", "1:1") || "1:1",
    model: ctx.settings.get("model", "") || "gpt-image-1",
    busy: false,
    status: "",
    history: [],
  };

  function renderUI() {
    const historyCards = state.history.map((entry) => ({
      type: "card",
      padding: 10,
      gap: 6,
      width: 220,
      children: [
        { type: "text", text: entry.name || entry.itemId, fontSize: 12, weight: "semibold" },
        { type: "text", text: entry.prompt, fontSize: 11, tone: "muted" },
        { type: "badge", text: entry.aspectRatio, tone: "accent" },
      ],
    }));

    ctx.ui.render({
      type: "window",
      padding: 16,
      gap: 12,
      children: [
        {
          type: "row",
          align: "between",
          children: [
            {
              type: "row",
              gap: 8,
              children: [
                { type: "text", text: "AI Image Studio", fontSize: 16, weight: "bold" },
                { type: "badge", text: state.model, tone: "accent" },
              ],
            },
            {
              type: "select",
              actionId: "aspect-select",
              value: state.aspectRatio,
              width: 120,
              options: [
                { value: "1:1", label: "1:1" },
                { value: "16:9", label: "16:9" },
                { value: "9:16", label: "9:16" },
                { value: "4:3", label: "4:3" },
                { value: "3:4", label: "3:4" },
                { value: "3:2", label: "3:2" },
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
                      text: "Configure your API Key in Settings -> Plugins -> AI Image & Video Generation, then generate images here or directly from Infinite Canvas.",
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

  renderUI();

  return {
    onEvent(ev) {
      if (ev.type !== "action") return;
      if (ev.actionId === "prompt-input") {
        state.prompt = String(ev.value ?? "");
      } else if (ev.actionId === "aspect-select") {
        state.aspectRatio = String(ev.value || "1:1");
        renderUI();
      } else if (ev.actionId === "run-generate") {
        const prompt = state.prompt.trim();
        if (!prompt) {
          state.status = "Enter a prompt first";
          renderUI();
          return;
        }
        state.busy = true;
        state.status = "Generating image...";
        renderUI();
        try {
          const res = ctx.plugins.call("official.ai-image", "generateImage", {
            prompt,
            aspectRatio: state.aspectRatio,
          });
          if (res && res.itemId) {
            state.history.unshift({
              itemId: res.itemId,
              name: (res.item && res.item.name) || prompt.slice(0, 32),
              prompt,
              aspectRatio: state.aspectRatio,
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
