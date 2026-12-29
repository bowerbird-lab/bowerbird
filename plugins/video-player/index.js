export default {
  /** @param {any} input */
  thumbnail(input) {
    const h = /** @type {any} */ (host);
    if (!input || !input.filePath || !h.media || typeof h.media.extractVideoFrame !== "function") {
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
