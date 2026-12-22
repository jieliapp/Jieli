package route

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jieliapp/jieli/backend/api/middleware"
	"github.com/jieliapp/jieli/backend/common"
	"github.com/jieliapp/jieli/backend/service/thread"
)

func registerTranscriptReader(api *gin.RouterGroup, cfg Config) {
	api.PUT("/threads/:id/bookmark", middleware.SessionAuth(cfg.SessionSecret, cfg.CookieSecure), func(c *gin.Context) {
		var input struct {
			Revision   string `json:"revision" binding:"required"`
			Position   *int   `json:"position" binding:"required,gte=0"`
			Bookmarked *bool  `json:"bookmarked" binding:"required"`
		}
		if c.ShouldBindJSON(&input) != nil {
			c.JSON(http.StatusBadRequest, common.Response{Message: "invalid bookmark"})
			return
		}
		request := thread.TranscriptRequest{ThreadKey: c.Param("id"), UserID: middleware.CurrentSessionUser(c).ID, Revision: input.Revision}
		err := thread.SetPromptBookmark(c.Request.Context(), request, *input.Position, *input.Bookmarked)
		transcriptResponse(c, *input.Bookmarked, err)
	})
	read := func(c *gin.Context) {
		request := thread.TranscriptRequest{ShareSlug: c.Param("slug"), ThreadKey: c.Param("id"), After: -1, Limit: thread.TranscriptPageLimit, Revision: c.Query("revision")}
		if request.ShareSlug == "" {
			if user, ok := middleware.ResolveSessionUser(c, cfg.SessionSecret); ok {
				request.UserID = user.ID
			}
		}
		bad := func() { c.JSON(http.StatusBadRequest, common.Response{Message: "invalid transcript cursor or limit"}) }
		request.Prompts = strings.HasSuffix(c.FullPath(), "/prompts")
		if request.Prompts && request.Revision == "" {
			bad()
			return
		}
		for _, key := range []string{"after", "before", "from"} {
			if !c.Request.URL.Query().Has(key) {
				continue
			}
			if request.Revision == "" || request.After >= 0 || request.Before != nil || request.From != nil || request.Tail || request.Prompts || c.Param("position") != "" {
				bad()
				return
			}
			if key == "before" && c.Query(key) == "end" {
				request.Tail = true
				continue
			}
			cursor, err := strconv.Atoi(c.Query(key))
			if err != nil || cursor < 0 {
				bad()
				return
			}
			switch key {
			case "after":
				request.After = cursor
			case "before":
				request.Before = &cursor
			case "from":
				request.From = &cursor
			}
		}
		if value, ok := c.GetQuery("limit"); ok {
			limit, err := strconv.Atoi(value)
			if err != nil || limit < 1 || limit > thread.TranscriptPageLimit {
				bad()
				return
			}
			request.Limit = limit
		}
		if value := c.Param("position"); value != "" {
			position, err := strconv.Atoi(value)
			if err != nil || position < 0 || request.Revision == "" {
				bad()
				return
			}
			request.Position = &position
		}
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Robots-Tag", "noindex")
		result, err := thread.ReadTranscript(c.Request.Context(), request)
		transcriptResponse(c, result, err)
	}
	for _, path := range []string{"/threads/:id/messages", "/share/:slug/messages"} {
		api.GET(path, read)
		api.GET(path+"/prompts", read)
		api.GET(path+"/:position", read)
	}
}

func transcriptResponse(c *gin.Context, result any, err error) {
	switch {
	case errors.Is(err, thread.ErrThreadNotFound):
		c.JSON(http.StatusNotFound, common.Response{Message: "thread not found"})
	case errors.Is(err, thread.ErrTranscriptChanged):
		c.JSON(http.StatusConflict, common.Response{Message: err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, common.Response{Message: "read transcript failed"})
	default:
		common.OK(c, result)
	}
}
