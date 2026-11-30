package actions

import (
	"log"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/labstack/echo/v4"
)

// tokenVerifyClient 토큰 검증 전용 클라이언트. 리다이렉트 응답은 따라가지 않고 검증 실패로 처리한다.
var tokenVerifyClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// requireVerifiedUser API 서버를 거치지 않고 프레임워크를 직접 호출하는 라우트용 미들웨어.
// IsTokenExistMiddleware는 쿠키 존재만 확인하므로, 핸들러가 본문을 읽거나 대상 주소를 조회하기 전에
// API 서버(POST /api/verifytoken, ProxyAuthMiddleware)로 사용자 토큰을 요청마다 검증한다.
// 결과는 캐시하지 않으며 204 이외의 응답이면 핸들러를 실행하지 않는다.
func requireVerifiedUser(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		// 프레임워크로 전달되는 토큰(applyFrameworkAuth)과 같은 context 값만 검증한다
		token, _ := c.Get("Authorization").(string)
		if strings.TrimSpace(token) == "" {
			return respondAuthError(c, http.StatusUnauthorized, "Missing authorization token")
		}
		if strings.ContainsFunc(token, unicode.IsControl) { // 헤더에 실을 수 없는 값
			return respondAuthError(c, http.StatusUnauthorized, "Invalid token")
		}

		verifyURL := API_SCHEME + "://" + API_ADDR + ":" + API_PORT + "/api/verifytoken"
		req, err := http.NewRequestWithContext(c.Request().Context(), http.MethodPost, verifyURL, nil)
		if err != nil {
			log.Printf("[requireVerifiedUser] failed to build request: %v", err)
			return respondAuthError(c, http.StatusServiceUnavailable, "Authentication service unavailable")
		}
		req.Header.Set("Authorization", token)

		resp, err := tokenVerifyClient.Do(req)
		if err != nil {
			log.Printf("[requireVerifiedUser] token verification failed: %v", err)
			return respondAuthError(c, http.StatusServiceUnavailable, "Authentication service unavailable")
		}
		resp.Body.Close()

		switch resp.StatusCode {
		case http.StatusNoContent:
			return next(c)
		case http.StatusUnauthorized:
			return respondAuthError(c, http.StatusUnauthorized, "Invalid token")
		default:
			log.Printf("[requireVerifiedUser] unexpected token verification status: %d", resp.StatusCode)
			return respondAuthError(c, http.StatusServiceUnavailable, "Authentication service unavailable")
		}
	}
}

// respondAuthError API 서버의 오류 응답(CustomErrorHandler)과 같은 형식으로 응답한다.
func respondAuthError(c echo.Context, code int, message string) error {
	return c.JSON(code, map[string]interface{}{
		"responseData": nil,
		"status":       map[string]interface{}{"code": code, "message": message},
	})
}
