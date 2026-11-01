package middleware

import (
	"net/http"

	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"

	"github.com/gin-gonic/gin"
)

const CurrentUserKey = "current_user"

// RequireActiveUser loads the user from the database and rejects suspended accounts.
// Role checks must rely on this value, never on the JWT/X-User-ID contents alone.
func RequireActiveUser(repo repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.MustGet(UserIDKey).(int)
		user, err := repo.FindByID(c.Request.Context(), userID)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
			c.Abort()
			return
		}
		if user.Status == models.UserStatusSuspended {
			c.JSON(http.StatusForbidden, gin.H{"error": "account suspended"})
			c.Abort()
			return
		}
		c.Set(CurrentUserKey, user)
		c.Next()
	}
}

func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(roles))
	for _, role := range roles {
		allowed[role] = true
	}
	return func(c *gin.Context) {
		value, exists := c.Get(CurrentUserKey)
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			c.Abort()
			return
		}
		user, ok := value.(*models.User)
		if !ok || !allowed[user.Role] {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			c.Abort()
			return
		}
		c.Next()
	}
}
