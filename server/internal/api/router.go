package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"pokerarena/internal/arena"
)

// NewRouter wires REST endpoints to arena operations.
func NewRouter(arenaSvc *arena.PokerArena) *gin.Engine {
	router := gin.Default()
	router.Use(cors.New(cors.Config{
		AllowAllOrigins: true,
		AllowMethods:    []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:    []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:   []string{"Content-Length"},
	}))
	v1 := router.Group("/api")

	v1.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	v1.POST("/players", func(c *gin.Context) {
		var req struct {
			Name          string `json:"name" binding:"required"`
			ModelName     string `json:"model_name"`
			StartingChips int    `json:"starting_chips"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		player, err := arenaSvc.CreatePlayer(c.Request.Context(), arena.CreatePlayerInput{
			Name:          req.Name,
			ModelName:     req.ModelName,
			StartingChips: req.StartingChips,
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, player)
	})

	v1.GET("/players", func(c *gin.Context) {
		players, err := arenaSvc.ListPlayers(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, players)
	})

	v1.POST("/tournaments", func(c *gin.Context) {
		var req struct {
			Name        string `json:"name" binding:"required"`
			Description string `json:"description"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		tournament, err := arenaSvc.CreateTournament(c.Request.Context(), req.Name, req.Description)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, tournament)
	})

	v1.POST("/games", func(c *gin.Context) {
		var req struct {
			PlayerIDs    []uint `json:"player_ids" binding:"required"`
			BigBlind     int    `json:"big_blind"`
			TournamentID *uint  `json:"tournament_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		gameModel, err := arenaSvc.CreateGame(c.Request.Context(), arena.CreateGameInput{
			PlayerIDs:    req.PlayerIDs,
			BigBlind:     req.BigBlind,
			TournamentID: req.TournamentID,
		})
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gameModel)
	})

	v1.GET("/games", func(c *gin.Context) {
		games, err := arenaSvc.ListGames(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, games)
	})

	v1.POST("/games/:id/start", func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid game id"})
			return
		}
		if _, err := arenaSvc.StartGame(c.Request.Context(), uint(id)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		snapshot, err := arenaSvc.GetGameSnapshot(c.Request.Context(), uint(id))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, snapshot)
	})

	v1.POST("/games/:id/step", func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid game id"})
			return
		}
		ctx := c.Request.Context()
		move, _, err := arenaSvc.StepGame(ctx, uint(id))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		snapshot, err := arenaSvc.GetGameSnapshot(ctx, uint(id))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"move":    move,
			"state":   snapshot,
			"message": "move executed",
		})
	})

	v1.GET("/games/:id", func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid game id"})
			return
		}
		snapshot, err := arenaSvc.GetGameSnapshot(context.Background(), uint(id))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, snapshot)
	})

	return router
}
