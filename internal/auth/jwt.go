package auth

import (
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// CustomClaims содержит стандартные поля JWT и наши кастомные (ID и Роль)
type CustomClaims struct {
	UserID int    `json:"user_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

func GenerateToken(userID int, role string) (string, error) {
	// Секретный ключ ОБЯЗАТЕЛЬНО должен браться из переменных окружения
	secretKey := os.Getenv("JWT_SECRET")
	if secretKey == "" {
		secretKey = "super-secret-dev-key" // Фолбэк только для локальной разработки
	}

	// Токен будет жить 24 часа.
	// Для MVP этого хватит, позже можно прикрутить Refresh-токены
	expirationTime := time.Now().Add(24 * time.Hour)

	claims := CustomClaims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	// Создаем токен, указывая алгоритм подписания (HMAC SHA-256)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// Подписываем токен нашим секретным ключом
	return token.SignedString([]byte(secretKey))
}
