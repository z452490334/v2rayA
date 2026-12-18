package controller

import (
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/server/service"
)

const (
	maxTrafficDays    = 3660
	maxMonitorMinutes = 7 * 24 * 60
)

func monitorMinutes(ctx *gin.Context) (int, bool) {
	minutes := 60
	if value := ctx.Query("minutes"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > maxMonitorMinutes {
			common.ResponseError(ctx, badRequest("minutes", fmt.Errorf("minutes must be an integer from 1 to %d", maxMonitorMinutes)))
			return 0, false
		}
		minutes = parsed
	}
	return minutes, true
}

// GetTraffic returns the recorded traffic totals and daily history.
func GetTraffic(ctx *gin.Context) {
	days := 90
	if value := ctx.Query("days"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > maxTrafficDays {
			common.ResponseError(ctx, badRequest("days", fmt.Errorf("days must be an integer from 1 to %d", maxTrafficDays)))
			return
		}
		days = parsed
	}
	stats, err := service.GetTrafficStats(days)
	if err != nil {
		common.ResponseError(ctx, logError(err))
		return
	}
	common.ResponseSuccess(ctx, stats)
}

// GetTrafficSpeed returns the minute-level traffic rates and their stability.
func GetTrafficSpeed(ctx *gin.Context) {
	minutes, ok := monitorMinutes(ctx)
	if !ok {
		return
	}
	stats, err := service.GetTrafficSpeed(minutes)
	if err != nil {
		common.ResponseError(ctx, logError(err))
		return
	}
	common.ResponseSuccess(ctx, stats)
}
