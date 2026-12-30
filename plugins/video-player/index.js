export default {
  /** @param {any} input */
  thumbnail(input) {
    const h = /** @type {any} */ (host);
    if (!input || !input.filePath || !h.media) {
      return null;
    }
    if (typeof h.media.extractVideoThumbnail === "function") {
      const fast = h.media.extractVideoThumbnail(input.filePath);
      if (fast && fast.ok) {
        return {
          width: fast.width || 0,
          height: fast.height || 0,
        };
      }
      return null;
    }
    if (typeof h.media.extractVideoFrame !== "function") {
      return null;
    }
    const res = h.media.extractVideoFrame(input.filePath);
    if (!res || !res.imageBase64) {
      return null;
    }
    return {
      imageBase64: res.imageBase64,
      width: res.width || 0,
      height: res.height || 0,
    };
  },
};
