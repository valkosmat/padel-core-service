package middleware

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Ключ, по которому мы будем хранить ID в контексте Gin
const UserIDKey = "user_id"

// RequireAuth — это Middleware, которое проверяет наличие заголовка X-User-ID
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. Пытаемся достать заголовок
		userIDStr := c.GetHeader("X-User-ID")
		if userIDStr == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized: missing X-User-ID header"})
			c.Abort() // Abort ОЧЕНЬ важен! Он прерывает цепочку вызовов, и запрос не дойдет до Хендлера
			return
		}

		// 2. Конвертируем в int
		userID, err := strconv.Atoi(userIDStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid X-User-ID format"})
			c.Abort()
			return
		}

		// 3. Сохраняем userID в контекст Gin для последующего использования в Хендлерах
		c.Set(UserIDKey, userID)

		// 4. Передаем управление следующему обработчику (вашему Хендлеру)
		c.Next()
	}
}
