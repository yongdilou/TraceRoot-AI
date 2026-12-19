package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/negativeknowledge"
)

type createNegativeKnowledgeRequest struct {
	Category string `json:"category" binding:"required"`
	Statement string `json:"statement" binding:"required"`
	Scope map[string]any `json:"scope"`
	Conditions map[string]any `json:"conditions"`
	Owner string `json:"owner"`
	EvidenceIDs []string `json:"evidence_ids"`
	EvidenceRationale string `json:"evidence_rationale" binding:"required"`
	ExpiresAt string `json:"expires_at"`
	InvalidationConditions []string `json:"invalidation_conditions"`
}
type invalidateNegativeKnowledgeRequest struct { Reason string `json:"reason" binding:"required"` }

func registerNegativeKnowledgeRoutes(api *gin.RouterGroup, service *negativeknowledge.Service) {
	if service==nil || !service.Enabled() { return }
	api.POST("/projects/:projectID/negative-knowledge",func(c *gin.Context){
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,64<<10)
		var req createNegativeKnowledgeRequest
		if err:=c.ShouldBindJSON(&req);err!=nil{
			c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_NEGATIVE_KNOWLEDGE_REQUEST","message":"A category and scoped statement are required."}})
			return
		}
		scope,err:=encodeNegativeKnowledgeObject(req.Scope);if err!=nil{c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_NEGATIVE_KNOWLEDGE_SCOPE","message":"scope must be a JSON object."}});return}
		conditions,err:=encodeNegativeKnowledgeObject(req.Conditions);if err!=nil{c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_NEGATIVE_KNOWLEDGE_CONDITIONS","message":"conditions must be a JSON object."}});return}
		item,err:=service.Create(c.Request.Context(),negativeknowledge.CreateInput{
			RequestID:c.GetString("request_id"),ProjectID:c.Param("projectID"),
			Category:negativeknowledge.Category(req.Category),Statement:req.Statement,
			Scope:scope,Conditions:conditions,Owner:req.Owner,EvidenceIDs:req.EvidenceIDs,EvidenceRationale:req.EvidenceRationale,
			ExpiresAt:req.ExpiresAt,InvalidationConditions:req.InvalidationConditions,
		})
		if err!=nil{writeNegativeKnowledgeError(c,err);return}
		c.Header("Cache-Control","no-store")
		c.JSON(http.StatusCreated,item)
	})
	api.GET("/projects/:projectID/negative-knowledge",func(c *gin.Context){
		limit,offset,ok:=parsePage(c)
		if !ok{c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_PAGE","message":"limit must be 1-100 and offset must be a non-negative integer."}});return}
		items,err:=service.List(c.Request.Context(),c.Param("projectID"),limit,offset)
		if err!=nil{writeNegativeKnowledgeError(c,err);return}
		c.Header("Cache-Control","no-store")
		c.JSON(http.StatusOK,gin.H{"items":items,"limit":limit,"offset":offset})
	})
	api.POST("/projects/:projectID/negative-knowledge/:id/invalidate",func(c *gin.Context){
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,8<<10)
		var req invalidateNegativeKnowledgeRequest
		if err:=c.ShouldBindJSON(&req);err!=nil{
			c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_NEGATIVE_KNOWLEDGE_INVALIDATION","message":"An invalidation reason is required."}})
			return
		}
		event,err:=service.Invalidate(c.Request.Context(),negativeknowledge.InvalidateInput{
			RequestID:c.GetString("request_id"),ProjectID:c.Param("projectID"),RecordID:c.Param("id"),Reason:req.Reason,
		})
		if err!=nil{writeNegativeKnowledgeError(c,err);return}
		c.Header("Cache-Control","no-store")
		c.JSON(http.StatusCreated,event)
	})
	api.GET("/projects/:projectID/negative-knowledge/:id/events",func(c *gin.Context){
		after,err:=strconv.ParseInt(c.DefaultQuery("after","0"),10,64)
		if err!=nil||after<0{c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_NEGATIVE_KNOWLEDGE_CURSOR","message":"after must be a non-negative event sequence."}});return}
		limit:=50
		if raw:=c.Query("limit");raw!=""{v,e:=strconv.Atoi(raw);if e!=nil||v<1||v>100{c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_NEGATIVE_KNOWLEDGE_LIMIT","message":"limit must be between 1 and 100."}});return};limit=v}
		page,err:=service.ListEvents(c.Request.Context(),c.Param("projectID"),c.Param("id"),after,limit)
		if err!=nil{writeNegativeKnowledgeError(c,err);return}
		c.Header("Cache-Control","no-store")
		c.JSON(http.StatusOK,page)
	})
}

func encodeNegativeKnowledgeObject(value map[string]any)([]byte,error){
	if value==nil{return nil,nil}
	return json.Marshal(value)
}
func writeNegativeKnowledgeError(c *gin.Context,err error){
	switch{
	case errors.Is(err,negativeknowledge.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable,gin.H{"error":gin.H{"code":"NEGATIVE_KNOWLEDGE_NOT_READY","message":"Negative knowledge storage is not configured."}})
	case errors.Is(err,negativeknowledge.ErrNotFound),errors.Is(err,negativeknowledge.ErrEvidenceNotFound):
		c.JSON(http.StatusNotFound,gin.H{"error":gin.H{"code":"NEGATIVE_KNOWLEDGE_RESOURCE_NOT_FOUND","message":"The project or referenced evidence was not found."}})
	case errors.Is(err,negativeknowledge.ErrAlreadyInvalidated):
		c.JSON(http.StatusConflict,gin.H{"error":gin.H{"code":"NEGATIVE_KNOWLEDGE_ALREADY_INVALIDATED","message":"This negative knowledge record already has an invalidation event."}})
	case errors.Is(err,negativeknowledge.ErrEvidenceInactive):
		c.JSON(http.StatusConflict,gin.H{"error":gin.H{"code":"NEGATIVE_KNOWLEDGE_EVIDENCE_INACTIVE","message":"Only ACTIVE evidence can be linked when the negative finding is recorded."}})
	case errors.Is(err,negativeknowledge.ErrInvalidInput):
		c.JSON(http.StatusBadRequest,gin.H{"error":gin.H{"code":"INVALID_NEGATIVE_KNOWLEDGE_INPUT","message":err.Error()}})
	default:
		c.JSON(http.StatusInternalServerError,gin.H{"error":gin.H{"code":"NEGATIVE_KNOWLEDGE_FAILED","message":"The negative knowledge operation could not be completed."}})
	}
}
