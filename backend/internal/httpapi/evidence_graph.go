package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencegraph"
)

func registerEvidenceGraphRoutes(api *gin.RouterGroup,service *evidencegraph.Service){
	if service==nil||!service.Enabled(){return}
	api.GET("/projects/:projectID/evidence-conflicts",func(c *gin.Context){
		limit:=250
		if raw:=c.Query("limit");raw!=""{
			value,err:=strconv.Atoi(raw)
			if err!=nil||value<1||value>500{c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_EVIDENCE_GRAPH_LIMIT","message":"limit must be between 1 and 500."}});return}
			limit=value
		}
		graph,err:=service.Build(c.Request.Context(),c.Param("projectID"),limit)
		if err!=nil{
			switch{
			case errors.Is(err,evidencegraph.ErrUnavailable):
				c.JSON(http.StatusServiceUnavailable,gin.H{"error":gin.H{"code":"EVIDENCE_GRAPH_NOT_READY","message":"Evidence graph storage is not configured."}})
			case errors.Is(err,evidencegraph.ErrInvalidInput):
				c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_EVIDENCE_GRAPH_INPUT","message":"A valid project ID and bounded limit are required."}})
			default:
				c.JSON(http.StatusInternalServerError,gin.H{"error":gin.H{"code":"EVIDENCE_GRAPH_FAILED","message":"The evidence conflict graph could not be loaded."}})
			}
			return
		}
		c.Header("Cache-Control","no-store")
		c.JSON(http.StatusOK,graph)
	})
}
