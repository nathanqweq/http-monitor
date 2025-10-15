package main

import (
	"encoding/json" // Novo pacote para JSON
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"strings"
	"time"
)

// Estrutura para os dados finais, usando tags JSON para os nomes dos campos.
type JSONResult struct {
	URL               string  `json:"url"`
	StatusCode        int     `json:"status_code"`
	ResponseTimeMs    float64 `json:"response_time_ms"`    // Tempo total em milissegundos
	TTFBMs            float64 `json:"ttfb_ms"`             // TTFB em milissegundos
	DownloadSpeedKBps float64 `json:"download_speed_kbps"` // Velocidade em KB/s
	HasError          int     `json:"has_error"`
	ErrorMessage      string  `json:"error_message"`
	StringFound       int     `json:"string_found"`
	CertExpireDays    int     `json:"cert_expire_days"`
}

// Result original, usada apenas internamente na função testURL
type Result struct {
	URL              string
	StatusCode       int
	ResponseTime     time.Duration
	TTFB             time.Duration
	DownloadSpeedBps float64
	HasError         int
	ErrorMessage     string
	StringFound      int
	CertExpireDays   int
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso: go run main.go <url> [string_para_buscar]")
		return
	}

	url := os.Args[1]
	searchString := ""
	if len(os.Args) >= 3 {
		searchString = os.Args[2]
	}

	result := testURL(url, searchString)

	// Conversão para a estrutura JSON
	jsonOutput := JSONResult{
		URL:               result.URL,
		StatusCode:        result.StatusCode,
		ResponseTimeMs:    float64(result.ResponseTime.Microseconds()) / 1000,
		TTFBMs:            float64(result.TTFB.Microseconds()) / 1000,
		DownloadSpeedKBps: result.DownloadSpeedBps / 1024,
		HasError:          result.HasError,
		ErrorMessage:      result.ErrorMessage,
		StringFound:       result.StringFound,
		CertExpireDays:    result.CertExpireDays,
	}

	// Codifica o resultado em JSON
	jsonBytes, err := json.MarshalIndent(jsonOutput, "", "  ")
	if err != nil {
		fmt.Println(`{"error": "Falha ao codificar JSON"}`)
		return
	}

	// Imprime o JSON no console
	fmt.Println(string(jsonBytes))
}

func testURL(url string, searchString string) Result {
	var ttfb time.Duration

	start := time.Now()

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return Result{URL: url, HasError: 1, ErrorMessage: err.Error(), StringFound: -1}
	}

	trace := &httptrace.ClientTrace{
		GotFirstResponseByte: func() {
			ttfb = time.Since(start)
		},
	}

	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))

	resp, err := http.DefaultClient.Do(req)
	responseTime := time.Since(start)

	if err != nil {
		return Result{
			URL:          url,
			ResponseTime: responseTime,
			HasError:     1,
			ErrorMessage: err.Error(),
			StringFound:  -1,
		}
	}
	defer resp.Body.Close()

	bodyStart := time.Now()
	// io.ReadAll ainda é necessário para o cálculo do tempo total e busca da string
	bodyBytes, err := io.ReadAll(resp.Body)
	downloadTime := time.Since(bodyStart)
	totalTime := responseTime + downloadTime

	if err != nil {
		return Result{
			URL:          url,
			ResponseTime: totalTime,
			StatusCode:   resp.StatusCode,
			HasError:     1,
			ErrorMessage: err.Error(),
			StringFound:  -1,
		}
	}

	// Velocidade de download
	var downloadSpeed float64
	downloadTimeSeconds := totalTime.Seconds()

	if downloadTimeSeconds > 0 {
		downloadSpeed = float64(len(bodyBytes)) / downloadTimeSeconds // bytes/segundo
	} else {
		downloadSpeed = 0.0
	}

	// String opcional
	stringFound := -1
	if searchString != "" {
		if strings.Contains(string(bodyBytes), searchString) {
			stringFound = 1
		} else {
			stringFound = 0
		}
	}

	// Certificado HTTPS
	certDays := -1
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		cert := resp.TLS.PeerCertificates[0]
		certDays = int(cert.NotAfter.Sub(time.Now()).Hours() / 24)
	}

	return Result{
		URL:              url,
		StatusCode:       resp.StatusCode,
		ResponseTime:     totalTime,
		TTFB:             ttfb,
		DownloadSpeedBps: downloadSpeed, // mantido em Bps (bytes/segundo) para cálculo interno
		HasError:         0,
		StringFound:      stringFound,
		CertExpireDays:   certDays,
	}
}
