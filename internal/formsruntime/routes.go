package formsruntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"github.com/pocketcontext-labs/pocketcontext-core/appserver"
	"github.com/pocketcontext-labs/pocketcontext-core/wakestream"
	"github.com/pocketcontext-labs/pocketcontext-core/wakewebhook"
	assets "github.com/pocketcontext-labs/pocketcontext-forms"
)

const portableBackupProjectStore = "forms.portable.project"

// Register wires all PocketContext Forms routes (owner, agent, asset, backup,
// and public respondent surfaces) onto the PocketBase application.
func Register(app core.App, ctx appserver.RegisterContext) error {
	projectDir := filepath.Dir(ctx.Project.DB)
	app.Store().Set(portableBackupProjectStore, ctx.Project)

	wakeBroker := wakestream.New(wakestream.Config{
		KeyPath:        filepath.Join(ctx.Project.Cache, "forms-wake.key"),
		IsCustomDomain: isCustomDomainRequest,
	})
	wakeBroker.Attach(app)

	wakeHook := wakewebhook.New(wakewebhook.Config{
		StorePath: filepath.Join(ctx.Project.Cache, "forms-wake-webhook.json"),
		AppName:   "forms",
	})
	wakeHook.Attach(app)

	uiFS, err := fs.Sub(assets.Assets, "ui/dist")
	if err != nil {
		uiFS = assets.Assets
	}

	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		bindCustomDomainGuard(e)
		registerAuthenticatedRoutes(e)
		if err := wakeBroker.RegisterRoutes(e, "/api/forms"); err != nil {
			return err
		}
		if err := wakeHook.RegisterRoutes(e, "/api/forms"); err != nil {
			return err
		}
		registerAssetRoutes(e, projectDir)
		registerPortableBackupRoute(e)
		registerPublicRoutes(e, uiFS)
		return e.Next()
	})
	return nil
}

func isCustomDomainRequest(r *http.Request) bool {
	custom := runtimeCustomDomain()
	if custom == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(r.Host))
	if idx := strings.IndexByte(host, ':'); idx >= 0 {
		host = host[:idx]
	}
	host = strings.TrimSuffix(host, ".")
	return host == custom
}

func bindCustomDomainGuard(e *core.ServeEvent) {
	e.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id:       "formsCustomDomainGuard",
		Priority: -1100,
		Func: func(re *core.RequestEvent) error {
			if !isCustomDomainRequest(re.Request) {
				return re.Next()
			}
			p := re.Request.URL.Path
			if p == "/up" ||
				strings.HasPrefix(p, "/f/") ||
				strings.HasPrefix(p, "/api/forms/public/") ||
				strings.HasPrefix(p, "/assets/") {
				return re.Next()
			}
			re.Response.Header().Set("Cache-Control", "no-store")
			re.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
			re.Response.WriteHeader(http.StatusNotFound)
			_, err := re.Response.Write([]byte("404 page not found\n"))
			return err
		},
	})
}

func registerAuthenticatedRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/forms/read", func(re *core.RequestEvent) error {
		re.Response.Header().Set("Cache-Control", "no-store")
		var req struct {
			Op    string         `json:"op"`
			Input map[string]any `json:"input"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(re.Response, re.Request.Body, 1<<20)).Decode(&req); err != nil {
			return re.BadRequestError("Invalid JSON request.", err)
		}
		if req.Input == nil {
			req.Input = map[string]any{}
		}
		out, err := handleReadCtx(re.Request.Context(), re.App, strings.TrimSpace(req.Op), req.Input)
		if err != nil {
			return writeAPIError(re, err)
		}
		return re.JSON(http.StatusOK, out)
	}).Bind(apis.RequireAuth("users"))

	writeHandler := func(actor string) func(*core.RequestEvent) error {
		return func(re *core.RequestEvent) error {
			re.Response.Header().Set("Cache-Control", "no-store")
			var req struct {
				Op             string         `json:"op"`
				Input          map[string]any `json:"input"`
				IdempotencyKey string         `json:"idempotency_key"`
				ReportedAgent  string         `json:"reported_agent"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(re.Response, re.Request.Body, 2<<20)).Decode(&req); err != nil {
				return re.BadRequestError("Invalid JSON request.", err)
			}
			if req.Input == nil {
				req.Input = map[string]any{}
			}
			out, err := handleWriteCtx(re.Request.Context(), re.App, strings.TrimSpace(req.Op), req.Input, actor, req.ReportedAgent, req.IdempotencyKey)
			if err != nil {
				return writeAPIError(re, err)
			}
			return re.JSON(http.StatusOK, out)
		}
	}

	e.Router.POST("/api/forms/write", writeHandler("owner")).Bind(apis.RequireAuth("users"))
	e.Router.POST("/api/forms/agent-write", writeHandler("agent")).Bind(apis.RequireAuth("users"))

	e.Router.GET("/api/forms/export/{id}", func(re *core.RequestEvent) error {
		re.Response.Header().Set("Cache-Control", "no-store")
		re.Response.Header().Set("X-Content-Type-Options", "nosniff")
		fid := strings.TrimSuffix(strings.TrimSpace(re.Request.PathValue("id")), ".csv")
		includeUnfinished := re.Request.URL.Query().Get("unfinished") == "1" || re.Request.URL.Query().Get("unfinished") == "true"
		filename, data, err := exportResponsesCSV(re.App, fid, includeUnfinished)
		if err != nil {
			return writeAPIError(re, err)
		}
		re.Response.Header().Set("Content-Type", "text/csv; charset=utf-8")
		re.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		re.Response.WriteHeader(http.StatusOK)
		_, err = re.Response.Write(data)
		return err
	}).Bind(apis.RequireAuth("users"))
}

func writeAPIError(re *core.RequestEvent, err error) error {
	var ae *apiError
	if errors.As(err, &ae) {
		return re.Error(ae.Status, ae.Message, nil)
	}
	return re.InternalServerError("Request failed.", err)
}
