package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

var (
	ctx       = context.Background()
	mongoDB   *mongo.Database
	redisCli  *redis.Client
	jwtSecret []byte
)

type User struct {
	ID       primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Email    string             `bson:"email" json:"email"`
	Password string             `bson:"password" json:"-"`
}

type Poll struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Question  string             `bson:"question" json:"question"`
	Options   []string           `bson:"options" json:"options"`
	Counts    []int64            `bson:"counts" json:"counts"`
	CreatedBy string             `bson:"createdBy" json:"createdBy"`
	CreatedAt time.Time          `bson:"createdAt" json:"createdAt"`
}

func main() {
	_ = godotenv.Load()
	jwtSecret = []byte(os.Getenv("JWT_SECRET"))

	// Connect MongoDB
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(os.Getenv("MONGO_URI")))
	if err != nil {
		log.Fatal("MongoDB error:", err)
	}
	mongoDB = client.Database("guvi_live_poll")
	fmt.Println("✅ Connected to MongoDB!")

	// Connect Redis
	opt, err := redis.ParseURL(os.Getenv("REDIS_URL"))
	if err != nil {
		log.Fatal("Redis URL error:", err)
	}
	redisCli = redis.NewClient(opt)
	if _, err := redisCli.Ping(ctx).Result(); err != nil {
		log.Fatal("Redis Ping error:", err)
	}
	fmt.Println("✅ Connected to Redis!")

	r := gin.Default()
	r.Use(cors.New(cors.Config{
		AllowAllOrigins:  true,
		AllowMethods:     []string{"GET", "POST", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	// Public Routes
	r.POST("/api/register", register)
	r.POST("/api/login", login)
	r.GET("/api/polls/:id", getPoll)
	r.POST("/api/polls/:id/vote", votePoll)
	r.GET("/api/polls/:id/stream", streamPoll)

	// Protected Route (Auth required to create poll)
	protected := r.Group("/api", authMiddleware())
	protected.POST("/polls", createPoll)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	r.Run(":" + port)
}

func register(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Email) == "" || len(body.Password) < 4 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Valid email and password (min 4 chars) required"})
		return
	}

	var existing User
	if err := mongoDB.Collection("users").FindOne(ctx, bson.M{"email": body.Email}).Decode(&existing); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Email already registered"})
		return
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	res, err := mongoDB.Collection("users").InsertOne(ctx, User{
		Email:    body.Email,
		Password: string(hash),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to register"})
		return
	}

	token := generateToken(res.InsertedID.(primitive.ObjectID).Hex())
	c.JSON(http.StatusOK, gin.H{"token": token, "email": body.Email})
}

func login(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input"})
		return
	}

	var user User
	if err := mongoDB.Collection("users").FindOne(ctx, bson.M{"email": body.Email}).Decode(&user); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(body.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	token := generateToken(user.ID.Hex())
	c.JSON(http.StatusOK, gin.H{"token": token, "email": user.Email})
}

func generateToken(userID string) string {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"userId": userID,
		"exp":    time.Now().Add(72 * time.Hour).Unix(),
	})
	t, _ := token.SignedString(jwtSecret)
	return t
}

func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Login required"})
			return
		}
		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			return jwtSecret, nil
		})
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			return
		}
		claims := token.Claims.(jwt.MapClaims)
		c.Set("userId", claims["userId"])
		c.Next()
	}
}

func createPoll(c *gin.Context) {
	var body struct {
		Question string   `json:"question"`
		Options  []string `json:"options"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Question) == "" || len(body.Options) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Question and at least 2 options are required"})
		return
	}

	var cleanOptions []string
	for _, opt := range body.Options {
		if trimmed := strings.TrimSpace(opt); trimmed != "" {
			cleanOptions = append(cleanOptions, trimmed)
		}
	}
	if len(cleanOptions) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "At least 2 non-empty options required"})
		return
	}

	counts := make([]int64, len(cleanOptions))
	poll := Poll{
		Question:  strings.TrimSpace(body.Question),
		Options:   cleanOptions,
		Counts:    counts,
		CreatedBy: c.GetString("userId"),
		CreatedAt: time.Now(),
	}

	res, err := mongoDB.Collection("polls").InsertOne(ctx, poll)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create poll"})
		return
	}
	poll.ID = res.InsertedID.(primitive.ObjectID)

	// Initialize Redis Hash counts
	redisKey := "poll:" + poll.ID.Hex()
	for i := range cleanOptions {
		redisCli.HSet(ctx, redisKey, strconv.Itoa(i), 0)
	}

	c.JSON(http.StatusOK, poll)
}

func getPoll(c *gin.Context) {
	idHex := c.Param("id")
	objID, err := primitive.ObjectIDFromHex(idHex)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid poll ID"})
		return
	}

	var poll Poll
	if err := mongoDB.Collection("polls").FindOne(ctx, bson.M{"_id": objID}).Decode(&poll); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Poll not found"})
		return
	}

	// Fetch live counts from Redis
	poll.Counts = getLiveCounts(idHex, len(poll.Options))
	c.JSON(http.StatusOK, poll)
}

func votePoll(c *gin.Context) {
	idHex := c.Param("id")
	objID, err := primitive.ObjectIDFromHex(idHex)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid poll ID"})
		return
	}

	var body struct {
		OptionIndex int `json:"optionIndex"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid vote data"})
		return
	}

	var poll Poll
	if err := mongoDB.Collection("polls").FindOne(ctx, bson.M{"_id": objID}).Decode(&poll); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Poll not found"})
		return
	}

	if body.OptionIndex < 0 || body.OptionIndex >= len(poll.Options) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid option selected"})
		return
	}

	// 1. Atomic increment in Redis
	redisKey := "poll:" + idHex
	redisCli.HIncrBy(ctx, redisKey, strconv.Itoa(body.OptionIndex), 1)

	// 2. Fetch updated counts and publish via Redis Pub/Sub
	counts := getLiveCounts(idHex, len(poll.Options))
	payload, _ := json.Marshal(counts)
	redisCli.Publish(ctx, "poll_updates:"+idHex, string(payload))

	// 3. Sync to MongoDB asynchronously
	go func() {
		mongoDB.Collection("polls").UpdateOne(context.Background(), bson.M{"_id": objID}, bson.M{"$set": bson.M{"counts": counts}})
	}()

	c.JSON(http.StatusOK, gin.H{"counts": counts})
}

func streamPoll(c *gin.Context) {
	idHex := c.Param("id")
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")

	pubsub := redisCli.Subscribe(ctx, "poll_updates:"+idHex)
	defer pubsub.Close()
	ch := pubsub.Channel()

	c.Stream(func(w io.Writer) bool {
		select {
		case msg := <-ch:
			c.SSEvent("message", msg.Payload)
			return true
		case <-c.Request.Context().Done():
			return false
		}
	})
}

func getLiveCounts(idHex string, numOptions int) []int64 {
	redisKey := "poll:" + idHex
	res, err := redisCli.HGetAll(ctx, redisKey).Result()
	counts := make([]int64, numOptions)
	if err != nil {
		return counts
	}
	for i := 0; i < numOptions; i++ {
		if val, ok := res[strconv.Itoa(i)]; ok {
			counts[i], _ = strconv.ParseInt(val, 10, 64)
		}
	}
	return counts
}
