package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/runtimetrace"
)

func registerRuntimeTraceRoutes(api *gin.RouterGroup, service *runtimetrace.Service) {
	if service == nil {
		return
	}
	api.POST("/otel/v1/traces", func(c *gin.Context) {
		mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || mediaType != "application/json" {
			c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": gin.H{
				"code": "OTLP_JSON_REQUIRED", "message": "This receiver accepts OTLP/HTTP JSON only.",
			}})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, runtimetrace.MaxPayloadBytes)
		payload, err := io.ReadAll(c.Request.Body)
		if err != nil {
			var maxBytes *http.MaxBytesError
			if errors.As(err, &maxBytes) {
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": gin.H{
					"code": "OTLP_PAYLOAD_TOO_LARGE", "message": "OTLP payload exceeds the configured size limit.",
				}})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
				"code": "INVALID_OTLP_PAYLOAD", "message": "The OTLP payload could not be read.",
			}})
			return
		}
		result, err := service.IngestOTLP(c.Request.Context(), c.GetHeader("X-TraceRoot-Project-ID"), payload)
		if err != nil {
			if errors.Is(err, runtimetrace.ErrInvalidRequest) || errors.Is(err, runtimetrace.ErrInvalidOTLP) {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_OTLP_REQUEST", "message": err.Error(),
				}})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
				"code": "OTLP_EVIDENCE_WRITE_FAILED", "message": "Runtime telemetry could not be persisted.",
			}})
			return
		}
		c.Header("X-TraceRoot-Evidence-ID", result.EvidenceID)
		c.Header("X-TraceRoot-Ingested-Spans", strconv.Itoa(result.IngestedSpans))
		// OTLP ExportTraceServiceResponse is an empty message on full success.
		c.JSON(http.StatusOK, gin.H{})
	})

	api.GET("/projects/:projectID/runtime-spans", func(c *gin.Context) {
		page, err := service.List(c.Request.Context(), runtimetrace.SpanFilter{
			ProjectID: c.Param("projectID"),
			TraceID: c.Query("trace_id"),
			ServiceName: c.Query("service_name"),
			Limit: parseLimit(c.Query("limit"), 100),
		})
		if err != nil {
			if errors.Is(err, runtimetrace.ErrInvalidRequest) {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
					"code": "INVALID_RUNTIME_SPAN_QUERY", "message": err.Error(),
				}})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
				"code": "RUNTIME_SPAN_QUERY_FAILED", "message": "Runtime span evidence could not be queried.",
			}})
			return
		}
		c.JSON(http.StatusOK, page)
	})
}

func parseLimit(value string, fallback int) int {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return parsed
}
