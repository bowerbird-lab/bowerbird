//go:build wasip1 && wasm

package main

import (
	"fmt"
	"math"

	"bowerbird/pkg/wasmplugin"
)

func buildInspectorUI() map[string]any {
	total := st.cols * st.rows
	meters := totalYarnMeters()
	droppedM := unraveledLengthMeters()
	pctWoven := int(math.Round(float64(1.0-clampf(st.unravelHead/max(float32(total), 1), 0, 1)) * 100))
	zoomPct := int(math.Round(float64(st.zoomGoal * 100)))

	statusLine := fmt.Sprintf("%d × %d (%d 针) · 总长 %.1f m", st.cols, st.rows, total, meters)
	metaLine := fmt.Sprintf("掉落 %.1f m · 完成 %d%% · 9.81 m/s² · 缩放 %d%%", droppedM, pctWoven, zoomPct)
	sourceLabel := "当前图片"
	if st.source == "demo" {
		sourceLabel = "经典三角演示"
	}

	actionLabel := "拆解毛衣"
	if st.unravelHead > float32(total)*0.45 {
		actionLabel = "重新织出"
	}

	children := []any{
		map[string]any{
			"type":    "card",
			"gap":     5,
			"padding": 10,
			"children": []any{
				map[string]any{
					"type":     "text",
					"text":     "毛衣针织预览",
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
					"text":     metaLine + " · " + sourceLabel,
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
					"text":     actionLabel,
					"variant":  "primary",
					"actionId": "knit.toggleWeave",
					"flexGrow": 1,
				},
				map[string]any{
					"type":     "button",
					"text":     "重置",
					"variant":  "secondary",
					"actionId": "knit.reset",
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "拆解视图", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "knit.mode",
					"value":    st.mode,
					"options": []any{
						map[string]any{"value": "knit", "label": "成衣织造 · 拆解与翻折"},
						map[string]any{"value": "path", "label": "走线拆解 · piece.ts"},
						map[string]any{"value": "elastic", "label": "弹性力学 · give.ts"},
						map[string]any{"value": "anatomy", "label": "针目解剖 · 正反与波形"},
						map[string]any{"value": "yarn", "label": "纱线构造 · 捻股与绒毛"},
						map[string]any{"value": "shader", "label": "光照着色 · strand.ts"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "视图缩放 (滚轮可缩放 / Shift+拖拽平移)", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type": "row",
					"gap":  4,
					"children": []any{
						map[string]any{"type": "button", "text": "1×", "variant": ternaryStr(math.Abs(float64(st.zoomGoal-1.0)) < 0.08, "primary", "secondary"), "actionId": "knit.zoom.1", "flexGrow": 1},
						map[string]any{"type": "button", "text": "2×", "variant": ternaryStr(math.Abs(float64(st.zoomGoal-2.0)) < 0.15, "primary", "secondary"), "actionId": "knit.zoom.2", "flexGrow": 1},
						map[string]any{"type": "button", "text": "4×", "variant": ternaryStr(math.Abs(float64(st.zoomGoal-4.0)) < 0.25, "primary", "secondary"), "actionId": "knit.zoom.4", "flexGrow": 1},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "针织密度", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "knit.density",
					"value":    st.density,
					"options": []any{
						map[string]any{"value": "20", "label": "粗棒针 (20 列)"},
						map[string]any{"value": "28", "label": "复古毛衣 (28 列)"},
						map[string]any{"value": "36", "label": "经典针织 (36 列)"},
						map[string]any{"value": "48", "label": "细腻提花 (48 列)"},
						map[string]any{"value": "64", "label": "精纺针织 (64 列)"},
						map[string]any{"value": "80", "label": "高密针织 (80 列)"},
						map[string]any{"value": "96", "label": "超密提花 (96 列)"},
						map[string]any{"value": "128", "label": "极限微针 (128 列)"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "毛线粗细", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "knit.thickness",
					"value":    st.thickness,
					"options": []any{
						map[string]any{"value": "fine", "label": "细羊绒"},
						map[string]any{"value": "balanced", "label": "经典毛线"},
						map[string]any{"value": "chunky", "label": "粗棒针"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "绒毛蓬松度", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "knit.fluff",
					"value":    st.fluff,
					"options": []any{
						map[string]any{"value": "off", "label": "利落无毛"},
						map[string]any{"value": "soft", "label": "柔和微绒"},
						map[string]any{"value": "fuzzy", "label": "马海毛丰绒"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "图案来源", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "knit.source",
					"value":    st.source,
					"options": []any{
						map[string]any{"value": "image", "label": "当前图片"},
						map[string]any{"value": "demo", "label": "经典三角演示"},
					},
				},
			},
		},
		map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "背景舞台", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type":     "select",
					"actionId": "knit.backdrop",
					"value":    st.backdrop,
					"options": []any{
						map[string]any{"value": "obsidian", "label": "深空纯黑"},
						map[string]any{"value": "charcoal", "label": "影棚炭灰"},
						map[string]any{"value": "warm", "label": "暖调暗房"},
					},
				},
			},
		},
		map[string]any{
			"type":     "toggle",
			"actionId": "knit.fold",
			"text":     "翻折查看反面",
			"subtext":  "展示反面横凸起伏（Purl）",
			"checked":  st.foldTarget > 0.5,
		},
		map[string]any{
			"type":     "toggle",
			"actionId": "knit.wireframe",
			"text":     "结构线框轮廓",
			"subtext":  "溶解至互锁线圈轮廓",
			"checked":  st.wireframe,
		},
		map[string]any{
			"type":     "toggle",
			"actionId": "knit.autoWeave",
			"text":     "进场自动织出",
			"subtext":  "打开图片时实时逐行编织",
			"checked":  st.autoWeave,
		},
	}

	if st.mode == "anatomy" {
		children = append(children, map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "针目视角", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type": "row",
					"gap":  4,
					"children": []any{
						map[string]any{"type": "button", "text": "正面 V", "variant": ternaryStr(st.anatomyPreset == "front", "primary", "secondary"), "actionId": "knit.anatomy.front", "flexGrow": 1},
						map[string]any{"type": "button", "text": "背面", "variant": ternaryStr(st.anatomyPreset == "back", "primary", "secondary"), "actionId": "knit.anatomy.back", "flexGrow": 1},
						map[string]any{"type": "button", "text": "U波形", "variant": ternaryStr(st.anatomyPreset == "wave", "primary", "secondary"), "actionId": "knit.anatomy.wave", "flexGrow": 1},
					},
				},
				map[string]any{
					"type":     "text",
					"text":     anatomyCaption(),
					"fontSize": 10.5,
					"tone":     "faint",
				},
			},
		})
	}

	if st.mode == "yarn" {
		children = append(children, map[string]any{
			"type": "column",
			"gap":  4,
			"children": []any{
				map[string]any{"type": "text", "text": "纱线构造层级", "fontSize": 11, "tone": "muted"},
				map[string]any{
					"type": "row",
					"gap":  4,
					"children": []any{
						map[string]any{"type": "button", "text": "线条", "variant": ternaryStr(st.yarnLayer == "line", "primary", "secondary"), "actionId": "knit.yarnLayer.line", "flexGrow": 1},
						map[string]any{"type": "button", "text": "捻股", "variant": ternaryStr(st.yarnLayer == "plies", "primary", "secondary"), "actionId": "knit.yarnLayer.plies", "flexGrow": 1},
						map[string]any{"type": "button", "text": "纤维", "variant": ternaryStr(st.yarnLayer == "hairs", "primary", "secondary"), "actionId": "knit.yarnLayer.hairs", "flexGrow": 1},
						map[string]any{"type": "button", "text": "绒毛", "variant": ternaryStr(st.yarnLayer == "fluff", "primary", "secondary"), "actionId": "knit.yarnLayer.fluff", "flexGrow": 1},
					},
				},
			},
		})
	}

	if st.mode == "shader" {
		children = append(children, map[string]any{
			"type":     "toggle",
			"actionId": "knit.shaderSolid",
			"text":     "实色毛线渲染",
			"subtext":  "切换线框纤维与真实光照质感",
			"checked":  st.shaderSolid,
		})
	}

	if st.mode == "path" {
		row, idxInRow, way, col := stitchIndexToRC(st.hoverStitch, st.cols)
		children = append(children, map[string]any{
			"type":    "card",
			"gap":     3,
			"padding": 10,
			"children": []any{
				map[string]any{"type": "text", "text": "piece.ts · 走线索引", "fontSize": 11, "tone": "accent", "weight": "semibold"},
				map[string]any{"type": "text", "text": fmt.Sprintf("stitch %d  ·  %.1f m from end", st.hoverStitch, float32(st.hoverStitch)*0.0205), "fontSize": 11},
				map[string]any{"type": "text", "text": fmt.Sprintf("row = %d   i = %d", row, idxInRow), "fontSize": 11, "tone": "muted"},
				map[string]any{"type": "text", "text": fmt.Sprintf("way = %d   col = %d", way, col), "fontSize": 11, "tone": "muted"},
			},
		})
	} else if st.mode == "elastic" {
		aw := st.elasticW
		ah := solveConservedHeight(aw)
		long, far, stiff := elasticLoopMetrics(aw, ah)
		pctW := int(math.Round(float64((aw/0.62 - 1.0) * 100)))
		pctH := int(math.Round(float64((ah/0.45 - 1.0) * 100)))
		children = append(children, map[string]any{
			"type":    "card",
			"gap":     3,
			"padding": 10,
			"children": []any{
				map[string]any{"type": "text", "text": "give.ts · 弹性张力", "fontSize": 11, "tone": "accent", "weight": "semibold"},
				map[string]any{"type": "text", "text": fmt.Sprintf("a + 2b = %.2f ℓ", (aw+2*ah)*0.405), "fontSize": 11},
				map[string]any{"type": "text", "text": fmt.Sprintf("宽 %+d%% · 高 %+d%%", pctW, pctH), "fontSize": 11, "tone": "muted"},
				map[string]any{"type": "text", "text": fmt.Sprintf("long=%.3f  far=%.2f  stiff=%.1f", long, far, stiff), "fontSize": 11, "tone": "muted"},
			},
		})
	} else if st.mode == "shader" {
		along, faces, bright := computeShaderReadout()
		children = append(children, map[string]any{
			"type":    "card",
			"gap":     3,
			"padding": 10,
			"children": []any{
				map[string]any{"type": "text", "text": "strand.ts · 纤维光照", "fontSize": 11, "tone": "accent", "weight": "semibold"},
				map[string]any{"type": "text", "text": fmt.Sprintf("along_ = %.2f", along), "fontSize": 11, "tone": "muted"},
				map[string]any{"type": "text", "text": fmt.Sprintf("faces  = %.2f", faces), "fontSize": 11, "tone": "muted"},
				map[string]any{"type": "text", "text": fmt.Sprintf("bright = %.2f", bright), "fontSize": 11},
			},
		})
	} else {
		children = append(children, map[string]any{
			"type":     "text",
			"text":     "提示：抓住已拆出纱线任意段即可继续抽线（尾部受地球重力自由掉落），左下拖拽翻折反面，滚轮缩放，Shift+拖拽平移",
			"fontSize": 10.5,
			"tone":     "faint",
		})
	}

	return map[string]any{
		"type":     "column",
		"gap":      10,
		"children": children,
	}
}

func anatomyCaption() string {
	if st.anatomyPreset == "back" || math.Abs(float64(st.anatomyYaw)) > 1.75 {
		return "From the back it's two bumps, its head and its foot."
	}
	if st.anatomyPreset == "wave" {
		return "One continuous undulating U-shaped wave of twisted yarn."
	}
	return "From the front it's a V. Its head and its foot are behind."
}

func ternaryStr(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

func inspectorUIKey() string {
	total := st.cols * st.rows
	pctWoven := int(math.Round(float64(1.0-clampf(st.unravelHead/max(float32(total), 1), 0, 1)) * 100))
	pctBucket := (pctWoven / 5) * 5
	if pctWoven == 0 || pctWoven == 100 {
		pctBucket = pctWoven
	}
	zoomPct := int(math.Round(float64(st.zoomGoal * 100)))
	foldOn := st.foldTarget > 0.5
	unravelBtn := st.unravelHead > float32(total)*0.45
	extra := ""
	switch st.mode {
	case "path":
		extra = fmt.Sprintf("p:%d", st.hoverStitch)
	case "elastic":
		extra = fmt.Sprintf("e:%d", int(math.Round(float64(st.elasticW*100))))
	case "shader":
		extra = fmt.Sprintf("s:%d:%t", int(math.Round(float64(st.lampX*20))), st.shaderSolid)
	case "anatomy":
		extra = "a:" + st.anatomyPreset
	case "yarn":
		extra = "y:" + st.yarnLayer
	}
	return fmt.Sprintf("%s|%d|%d|%d|%d|%s|%s|%s|%s|%s|%t|%t|%t|%t|%s",
		st.mode, st.cols, st.rows, pctBucket, zoomPct,
		st.density, st.thickness, st.fluff, st.source, st.backdrop,
		foldOn, st.wireframe, st.autoWeave, unravelBtn, extra,
	)
}

func pushUI(force bool) {
	key := inspectorUIKey()
	if !force && key == st.lastUIKey {
		return
	}
	if !force && st.frameCount-st.lastUIPushFrame < 6 {
		return
	}
	st.lastUIKey = key
	st.lastUIPushFrame = st.frameCount
	_ = wasmplugin.UIRender(buildInspectorUI())
}
