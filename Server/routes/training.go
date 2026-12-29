package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/nguyenduythuankttk/PBL4/server/internal/training"
	"github.com/nguyenduythuankttk/PBL4/server/internal/upload"
	"github.com/nguyenduythuankttk/PBL4/server/pkg/aiclient"
	"gorm.io/gorm"
)

// ai: cùng client với registerScan, để đổi version / lượt train xong xoá ngưỡng model phiên quét đang nhớ
func registerTraining(admin *gin.RouterGroup, db *gorm.DB, ai *aiclient.Client, images *upload.Uploader) {
	h := training.NewHandler(training.NewService(training.NewRepository(db), ai), images)
	admin.GET("/models", h.Models)
	admin.POST("/models/:version/activate", h.ActivateModel)
	admin.GET("/models/:version/report", h.ModelReport)
	admin.POST("/training-jobs", h.StartJob)
	admin.GET("/training-jobs", h.Jobs)
	admin.POST("/training-jobs/:id/cancel", h.CancelJob)
	admin.GET("/foods/:id/training-samples", h.Samples)
	admin.POST("/foods/:id/training-samples", h.AddSamples)
	admin.GET("/foods/:id/training-samples/:sha1.jpg", h.SampleImage)
	admin.DELETE("/foods/:id/training-samples/:sha1", h.DeleteSample)
	admin.GET("/training-candidates", h.Candidates)
	admin.POST("/training-candidates/:scan_id", h.JudgeCandidate)
}
