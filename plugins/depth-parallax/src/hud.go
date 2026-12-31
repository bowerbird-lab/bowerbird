//go:build wasip1 && wasm

package main

import (
	"fmt"
	"math"

	"bowerbird/pkg/wasmplugin"
)

func buildInspectorUI() map[string]any {
	statusLine := fmt.Sprintf("FastDepth GPU · %d×%d", st.imgW, st.imgH)
	if st.computing {
		statusLine = "正在 GPU 计算深度…"
	} else if st.computeFailed != "" {
		statusLine = st.computeFailed
	}
	metaLine := fmt.Sprintf("深度 %d×%d · 填充 %d×%d · 视差 %.0f%%", st.depthW, st.depthH, st.fillW, st.fillH, st.strength*100)
	if st.normMode == "metric" {
		metaLine += " · 0.6–8m"
	} else {
		metaLine += " · 自适应"
	}

	children := []any{
		map[string]any{
			"type":    "card",
			"gap":     5,
			"padding": 10,
			"children": []any{
				map[string]any{
					"type":     "text",
					"text":     "3D 视差景深预览",
					"fontSize": 13,
					"weight":   "semibold",
				},
				map[string]any{
					"type":     "text",
					"text":     statusLine,
					"fontSize": 11,
					"tone":     "muted",
				},
				map[string]any{
					"type":     "text",
					"text":     metaLine,
					"fontSize": 11,
					"tone":     "faint",
				},
			},
		},
		map[string]any{
			"type": "row",
			"gap":  6,
			"children": []any{
				map[string]any{
					"type":     "button",
					"text":     "重新计算",
					"variant":  "primary",
					"actionId": "dp.recompute",
					"flexGrow": 1,
				},
				map[string]any{
					"type":     "button",
					"text":     "重置视角",
					"variant":  "secondary",
					"actionId": "dp.reset",
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "图层模式", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.layer",
					"value":    st.layer,
					"options": []any{
						map[string]any{"value": "image", "label": "完整视差 (Image)"},
						map[string]any{"value": "foreground", "label": "前景抠图 (Foreground)"},
						map[string]any{"value": "flat", "label": "平面层 (Flat)"},
						map[string]any{"value": "background", "label": "补全背景 (Background)"},
					},
				},
			},
		},
		map[string]any{
			"type":     "toggle",
			"actionId": "dp.depthView",
			"text":     "查看深度图",
			"subtext":  "亮处为前景，暗处为远景",
			"checked":  st.depthView,
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "视差强度", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.strength",
					"value":    formatOptFloat(st.strength),
					"options": []any{
						map[string]any{"value": "0.02", "label": "柔和 (2%)"},
						map[string]any{"value": "0.04", "label": "标准 (4%)"},
						map[string]any{"value": "0.06", "label": "明显 (6%)"},
						map[string]any{"value": "0.09", "label": "强烈 (9%)"},
						map[string]any{"value": "0.12", "label": "戏剧 (12%)"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "静止焦平面", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.focusDepth",
					"value":    formatOptFloat(st.focusDepth),
					"options": []any{
						map[string]any{"value": "0.15", "label": "远景"},
						map[string]any{"value": "0.35", "label": "中远"},
						map[string]any{"value": "0.50", "label": "居中"},
						map[string]any{"value": "0.70", "label": "中近"},
						map[string]any{"value": "0.90", "label": "前景"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "景深虚化 (DoF)", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.focusBlur",
					"value":    formatOptFloat(st.focusBlur),
					"options": []any{
						map[string]any{"value": "0.00", "label": "关闭"},
						map[string]any{"value": "0.35", "label": "柔和散景"},
						map[string]any{"value": "0.65", "label": "电影景深"},
						map[string]any{"value": "1.00", "label": "大光圈虚化"},
					},
				},
			},
		},
	}

	if st.focusBlur > 0.01 {
		children = append(children, map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "虚化触发时机", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.focusBlurOn",
					"value":    st.focusBlurOn,
					"options": []any{
						map[string]any{"value": "always", "label": "始终开启"},
						map[string]any{"value": "hover", "label": "悬停时开启"},
					},
				},
			},
		})
	}

	if st.layer == "foreground" || st.layer == "background" {
		children = append(children, map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "前背景分割阈值", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.cutoff",
					"value":    formatOptFloat(st.cutoff),
					"options": []any{
						map[string]any{"value": "0.35", "label": "35% (包含中景)"},
						map[string]any{"value": "0.50", "label": "50% (均衡)"},
						map[string]any{"value": "0.60", "label": "60% (默认)"},
						map[string]any{"value": "0.75", "label": "75% (仅近景)"},
					},
				},
			},
		})
	}

	children = append(children,
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "深度归一化", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.normMode",
					"value":    st.normMode,
					"options": []any{
						map[string]any{"value": "auto", "label": "自适应范围 (Auto)"},
						map[string]any{"value": "metric", "label": "物理距离 (0.6–8m)"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "边缘缩放策略", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.zoom",
					"value":    st.zoomMode,
					"options": []any{
						map[string]any{"value": "auto", "label": "自动防黑边 (Auto)"},
						map[string]any{"value": "fixed", "label": "固定裁剪 (Fixed)"},
						map[string]any{"value": "none", "label": "不缩放 (None)"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "空闲动态", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "dp.idle",
					"value":    st.idle,
					"options": []any{
						map[string]any{"value": "sway", "label": "轻柔摆动"},
						map[string]any{"value": "none", "label": "静止"},
					},
				},
			},
		},
		map[string]any{
			"type":     "toggle",
			"actionId": "dp.refine",
			"text":     "色彩引导双边上采样",
			"subtext":  "JBU 让深度边界贴合原图轮廓",
			"checked":  st.refine,
		},
		map[string]any{
			"type":     "toggle",
			"actionId": "dp.sharpen",
			"text":     "闭运算与边缘锐化",
			"subtext":  "消除前景边缘鬼影与拖尾",
			"checked":  st.sharpen,
		},
		map[string]any{
			"type":     "toggle",
			"actionId": "dp.invert",
			"text":     "反向视差",
			"subtext":  "翻转鼠标与视差移动方向",
			"checked":  st.invert,
		},
		map[string]any{
			"type":     "text",
			"text":     "提示：移动鼠标驱动 3D 视差与跟焦散景，双击画面重置视角。",
			"fontSize": 10.5,
			"tone":     "faint",
		},
	)

	return map[string]any{
		"type":     "column",
		"gap":      10,
		"children": children,
	}
}

func formatOptFloat(v float32) string {
	return fmt.Sprintf("%.2f", float64(v))
}

func inspectorUIKey() string {
	return fmt.Sprintf("%t|%s|%d|%d|%d|%d|%s|%t|%d|%d|%d|%s|%d|%s|%s|%s|%t|%t|%t",
		st.computing, st.computeFailed, st.imgW, st.imgH, st.depthW, st.depthH,
		st.layer, st.depthView,
		int(math.Round(float64(st.strength*100))),
		int(math.Round(float64(st.focusDepth*100))),
		int(math.Round(float64(st.focusBlur*100))),
		st.focusBlurOn,
		int(math.Round(float64(st.cutoff*100))),
		st.normMode, st.zoomMode, st.idle, st.refine, st.sharpen, st.invert,
	)
}

func pushUI(force bool) {
	key := inspectorUIKey()
	if !force && key == st.lastUIKey {
		return
	}
	st.lastUIKey = key
	_ = wasmplugin.UIRender(buildInspectorUI())
}
