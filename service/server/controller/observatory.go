package controller

import (
	"github.com/gin-gonic/gin"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/server/service"
)

// GetObservatoryStats returns the stability of the core's group health checks.
func GetObservatoryStats(ctx *gin.Context) {
	minutes, ok := monitorMinutes(ctx)
	if !ok {
		return
	}
	stats, err := service.GetObservatoryStats(minutes)
	if err != nil {
		common.ResponseError(ctx, logError(err))
		return
	}
	common.ResponseSuccess(ctx, stats)
}
