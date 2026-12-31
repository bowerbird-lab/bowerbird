const INITIAL_BYTES = 256 * 1024;
const STEP_BYTES = 256 * 1024;
const MAX_DISPLAY_BYTES = 2 * 1024 * 1024;
const BLOCK_CHAR_LIMIT = 3000;

/** @param {string} raw */
function splitTextBlocks(raw) {
  const text = String(raw || "");
  if (text.length <= BLOCK_CHAR_LIMIT) {
    return [text];
  }
  const blocks = [];
  let start = 0;
  while (start < text.length) {
    let end = Math.min(start + BLOCK_CHAR_LIMIT, text.length);
    if (end < text.length) {
      const nl = text.lastIndexOf("\n", end);
      if (nl > start + BLOCK_CHAR_LIMIT / 2) {
        end = nl + 1;
      }
    }
    blocks.push(text.slice(start, end));
    start = end;
  }
  return blocks;
}

/** @param {any} ctx */
export async function mount(ctx) {
  const item = ctx.item || {};
  const ext = String(item.extension || "").replace(/^\./, "").toLowerCase();
  const totalBytes = typeof ctx.assets.size === "function" ? Number(ctx.assets.size() || 0) : Number(item.size || 0);
  let loadedLimit = INITIAL_BYTES;
  let unmounted = false;

  async function loadAndRender() {
    ctx.setStatus("Loading document...");
    try {
      let text = "";
      let truncated = false;
      if (ext === "prompt" && typeof item.prompt === "string" && item.prompt.trim() !== "") {
        text = item.prompt;
      } else {
        text = await ctx.assets.readText(loadedLimit);
        truncated = totalBytes > loadedLimit;
      }
      if (unmounted) return;
      ctx.setStatus("");
      const blocks = splitTextBlocks(text);
      /** @type {any[]} */
      const children = blocks.map((chunk) => ({
        type: "text",
        text: chunk,
        fontSize: 13,
        selectable: true,
        wrap: true,
      }));
      if (truncated) {
        const shownKB = Math.round(loadedLimit / 1024);
        const totalKB = Math.max(shownKB, Math.round(totalBytes / 1024));
        /** @type {any[]} */
        const rowChildren = [
          {
            type: "text",
            text: `Showing first ${shownKB} KB of ${totalKB} KB`,
            fontSize: 11,
            tone: "muted",
          },
        ];
        if (loadedLimit < MAX_DISPLAY_BYTES) {
          rowChildren.push({
            type: "button",
            actionId: "loadMore",
            text: "Load More",
            variant: "secondary",
          });
        }
        children.push({
          type: "row",
          align: "between",
          gap: 8,
          children: rowChildren,
        });
      }
      ctx.ui.renderStage({
        type: "scroll",
        testId: "preview-document",
        padding: 28,
        align: "center",
        children: [
          {
            type: "box",
            maxWidth: 820,
            gap: 8,
            children,
          },
        ],
      });
    } catch (err) {
      if (!unmounted) {
        ctx.setStatus(String(err || "Unable to load document."));
      }
    }
  }

  await loadAndRender();

  return {
    /** @param {any} ev */
    async onEvent(ev) {
      if (ev && ev.type === "action" && ev.actionId === "loadMore" && loadedLimit < MAX_DISPLAY_BYTES) {
        loadedLimit = Math.min(MAX_DISPLAY_BYTES, loadedLimit + STEP_BYTES);
        await loadAndRender();
      }
    },
    onUnmount() {
      unmounted = true;
      ctx.ui.clearStage();
    },
  };
}
