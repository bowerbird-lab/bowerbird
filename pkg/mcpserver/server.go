package mcpserver

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"bowerbird/skills"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverInstructions = `You are connected to Bowerbird, a local visual asset and media library.
Use atomic tools in combination to inspect open windows and libraries, search assets, view images, import new images/media (local file, URL, or base64), and organize tags, folders, metadata, or page collections (variant groups).
- When multiple windows or libraries may be open, call list_windows first to see every open window and its library, view, and selection.
- When the user mentions "selected", "these", "current folder", or "what I'm looking at", call get_workspace_context (optionally with window_key) first.
- Item IDs may be passed as raw IDs or library-qualified "<libraryId>:<itemId>" references (copied directly from Bowerbird). Qualified IDs automatically route tool calls to the right library.
- Before creating new tags or folders, call list_tags and list_folders to match the user's existing taxonomy.
- Use get_random_items to draw one or more distinct random items from a library (optionally filtered by query, tags, folder, types, color, orientation, size, or rating) for inspiration or creative prompts.
- Prefer batch operations (get_items, get_item_images, update_item_tags, update_item_folders, update_items, import_items) and kind="thumbnail" for get_item_images.
- Use import_items for single or multiple assets (with shared defaults and optional group_as_collection=true) from file_path, url, or base64.
- Collections / Page Groups (集合 / 页面组) map to get_variant_groups and update_variant_groups (set, link, unlink, set_primary, reorder).
- Additional capabilities and plugin skills are provided dynamically by installed and enabled plugins. Check the Plugin References section in ` + skills.DefaultSkillURI + ` or call get_skill (with optional reference parameter) before using plugin tools.
- trash_items requires special Move to Trash permission in Settings -> MCP; permanent deletion and emptying Trash are never exposed.
- For full query syntax, composable workflows, and guardrails, read the MCP resource ` + skills.DefaultSkillURI + ` or call get_skill.`

type Server struct {
	backend       Backend
	mcpServer     *mcp.Server
	httpHandler   http.Handler
	activity      *activityTracker
	dynamic       *dynamicRegistry
	skillMu       sync.RWMutex
	skillMarkdown string
	skillRefs     []skills.SkillReference
	skillURIs     []string
}

func New(backend Backend) *Server {
	s := &Server{
		backend:       backend,
		activity:      newActivityTracker(),
		dynamic:       newDynamicRegistry(),
		skillMarkdown: skills.DefaultSkillMarkdown,
	}
	s.mcpServer = mcp.NewServer(
		&mcp.Implementation{
			Name:    "bowerbird",
			Title:   "Bowerbird",
			Version: Version,
		},
		&mcp.ServerOptions{
			Instructions: serverInstructions,
		},
	)
	s.mcpServer.AddReceivingMiddleware(s.activityMiddleware())
	s.registerResources()
	s.registerPrompts()
	s.registerTools()
	s.httpHandler = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return s.mcpServer
	}, nil)
	return s
}

func (s *Server) MCPServer() *mcp.Server {
	return s.mcpServer
}

const maxMCPRequestBodyBytes = 72 << 20

func (s *Server) HTTPHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		settings := DefaultSettings()
		if s.backend != nil {
			settings = s.backend.GetSettings()
		}
		if !settings.Enabled {
			writeHTTPError(w, http.StatusServiceUnavailable, "MCP_DISABLED", "Bowerbird MCP server is disabled in Settings")
			return
		}
		if settings.RequireToken && strings.TrimSpace(settings.Token) != "" {
			if !authorizeRequest(r, settings.Token) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="bowerbird-mcp"`)
				writeHTTPError(w, http.StatusUnauthorized, "UNAUTHORIZED", "valid bearer token is required")
				return
			}
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxMCPRequestBodyBytes)
		}
		s.httpHandler.ServeHTTP(w, r)
	})
}

func authorizeRequest(r *http.Request, expected string) bool {
	expected = strings.TrimSpace(expected)
	if expected == "" {
		return true
	}
	provided := ""
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			provided = strings.TrimSpace(auth[7:])
		}
	}
	if provided == "" {
		provided = strings.TrimSpace(r.Header.Get("X-MCP-Token"))
	}
	if provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func writeHTTPError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "error",
		"code":    code,
		"message": message,
	})
}

func (s *Server) currentSkillMarkdown() string {
	s.skillMu.RLock()
	defer s.skillMu.RUnlock()
	if s.skillMarkdown == "" {
		return skills.DefaultSkillMarkdown
	}
	return s.skillMarkdown
}

func (s *Server) currentSkillRefs() []skills.SkillReference {
	s.skillMu.RLock()
	defer s.skillMu.RUnlock()
	if len(s.skillRefs) == 0 {
		return nil
	}
	out := make([]skills.SkillReference, len(s.skillRefs))
	copy(out, s.skillRefs)
	return out
}

func (s *Server) SyncPluginSkills(refs []skills.SkillReference) {
	if s == nil || s.mcpServer == nil {
		return
	}
	cleanRefs := skills.NormalizeSkillReferences(refs)
	composed := skills.ComposeSkillMarkdown(skills.DefaultSkillMarkdown, cleanRefs)

	s.skillMu.Lock()
	oldURIs := s.skillURIs
	s.skillRefs = cleanRefs
	s.skillMarkdown = composed
	newURIs := make([]string, 0, len(cleanRefs))
	for _, r := range cleanRefs {
		newURIs = append(newURIs, r.URI())
	}
	s.skillURIs = newURIs
	s.skillMu.Unlock()

	if len(oldURIs) > 0 {
		s.mcpServer.RemoveResources(oldURIs...)
	}
	s.mcpServer.AddResource(&mcp.Resource{
		URI:         skills.DefaultSkillURI,
		Name:        skills.DefaultSkillName,
		Title:       "Bowerbird MCP Skill",
		Description: skills.DefaultSkillDescription,
		MIMEType:    "text/markdown",
		Size:        int64(len(composed)),
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{
				{
					URI:      req.Params.URI,
					MIMEType: "text/markdown",
					Text:     s.currentSkillMarkdown(),
				},
			},
		}, nil
	})
	for _, rawRef := range cleanRefs {
		ref := rawRef
		uri := ref.URI()
		s.mcpServer.AddResource(&mcp.Resource{
			URI:         uri,
			Name:        ref.Name,
			Title:       ref.Name,
			Description: ref.Description,
			MIMEType:    "text/markdown",
			Size:        int64(len(ref.Content)),
		}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			targetURI := uri
			if req != nil && req.Params != nil && strings.TrimSpace(req.Params.URI) != "" {
				targetURI = req.Params.URI
			}
			return &mcp.ReadResourceResult{
				Contents: []*mcp.ResourceContents{
					{
						URI:      targetURI,
						MIMEType: "text/markdown",
						Text:     ref.Content,
					},
				},
			}, nil
		})
	}
}

func (s *Server) registerResources() {
	s.mcpServer.AddResource(&mcp.Resource{
		URI:         skills.DefaultSkillURI,
		Name:        skills.DefaultSkillName,
		Title:       "Bowerbird MCP Skill",
		Description: skills.DefaultSkillDescription,
		MIMEType:    "text/markdown",
		Size:        int64(len(s.currentSkillMarkdown())),
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{
				{
					URI:      req.Params.URI,
					MIMEType: "text/markdown",
					Text:     s.currentSkillMarkdown(),
				},
			},
		}, nil
	})
}

func (s *Server) registerPrompts() {
	s.mcpServer.AddPrompt(&mcp.Prompt{
		Name:        "bowerbird-guide",
		Title:       "Bowerbird MCP Usage Guide",
		Description: "Load the bundled Bowerbird skill with atomic tool patterns, query syntax, and enabled plugin references.",
	}, func(_ context.Context, _ *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Description: skills.DefaultSkillDescription,
			Messages: []*mcp.PromptMessage{
				{
					Role:    "user",
					Content: &mcp.TextContent{Text: s.currentSkillMarkdown()},
				},
			},
		}, nil
	})

	s.mcpServer.AddPrompt(&mcp.Prompt{
		Name:        "organize-selection",
		Title:       "Organize Selected Items",
		Description: "Inspect the currently selected items in Bowerbird and organize their tags, folders, and metadata.",
		Arguments: []*mcp.PromptArgument{
			{
				Name:        "goal",
				Description: "Optional organization goal or naming/tagging convention",
				Required:    false,
			},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		goal := ""
		if req != nil && req.Params != nil {
			goal = strings.TrimSpace(req.Params.Arguments["goal"])
		}
		text := "Inspect my current Bowerbird selection with get_workspace_context(include_items=true), check existing taxonomy with list_tags and list_folders, inspect thumbnails via get_item_images when visual context is needed, and organize the selected items using batch update tools."
		if goal != "" {
			text += "\n\nGoal: " + goal
		}
		return &mcp.GetPromptResult{
			Description: "Organize currently selected Bowerbird items",
			Messages: []*mcp.PromptMessage{
				{
					Role:    "user",
					Content: &mcp.TextContent{Text: text},
				},
			},
		}, nil
	})

	s.mcpServer.AddPrompt(&mcp.Prompt{
		Name:        "triage-untagged",
		Title:       "Triage Untagged & Uncategorized Items",
		Description: "Find untagged or uncategorized assets in Bowerbird and propose or apply a tidy organization plan.",
	}, func(_ context.Context, _ *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Description: "Triage untagged and uncategorized Bowerbird items",
			Messages: []*mcp.PromptMessage{
				{
					Role: "user",
					Content: &mcp.TextContent{
						Text: "Check get_library_stats, list_tags, and list_folders, then fetch a batch of untagged or uncategorized items with search_items. Inspect thumbnails where helpful, summarize a clear tagging/folder plan, and apply updates in batches.",
					},
				},
			},
		}, nil
	})
}

func (s *Server) requireWrite() error {
	if s.backend == nil {
		return ErrNoActiveLibrary
	}
	if !s.backend.GetSettings().AllowWrite {
		return ErrReadOnly
	}
	return nil
}

func (s *Server) requireTrash() error {
	if err := s.requireWrite(); err != nil {
		return err
	}
	if !s.backend.GetSettings().AllowTrash {
		return ErrTrashDisabled
	}
	return nil
}
