package core

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestMobileAPIEndpoints(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mobile_api_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tempDir, "userdata"))

	mgr := NewLibraryManager()
	defer func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
	}()

	info, err := mgr.CreateLibrary(tempDir, "MobileTestLib")
	if err != nil {
		t.Fatalf("failed to create library: %v", err)
	}
	if info == nil {
		t.Fatal("expected non-nil library info")
	}

	mobileSrv := mgr.GetMobileServer()
	if mobileSrv == nil {
		t.Fatal("expected non-nil mobile server")
	}

	port := mobileSrv.GetPort()
	if port <= 0 {
		t.Fatalf("expected positive server port, got %d", port)
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	// 1. Test GET /api/v1/status (unauthenticated)
	resp, err := http.Get(baseURL + "/api/v1/status")
	if err != nil {
		t.Fatalf("GET /api/v1/status failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for status, got %d", resp.StatusCode)
	}
	var status MobileStatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatalf("failed to decode status response: %v", err)
	}
	if status.Name != "MobileTestLib" {
		t.Errorf("expected library name MobileTestLib, got %s", status.Name)
	}
	if status.Version != MobileServerVersion {
		t.Errorf("expected version %s, got %s", MobileServerVersion, status.Version)
	}
	if !status.PairingRequired {
		t.Errorf("expected pairingRequired to be true by default")
	}

	// 2. Test accessing protected endpoint without token (should fail 401)
	resp, err = http.Get(baseURL + "/api/v1/items")
	if err != nil {
		t.Fatalf("GET /api/v1/items without auth failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthorized, got %d", resp.StatusCode)
	}

	// 3. Test POST /api/v1/pair with wrong code (should fail 401 and return {"error":"invalid_code"})
	pairPayload := map[string]string{
		"code":       "000000_wrong",
		"deviceName": "TestPhone",
	}
	pairBody, _ := json.Marshal(pairPayload)
	resp, err = http.Post(baseURL+"/api/v1/pair", "application/json", bytes.NewReader(pairBody))
	if err != nil {
		t.Fatalf("POST /api/v1/pair failed: %v", err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong pairing code, got %d", resp.StatusCode)
	}
	var errResp map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&errResp)
	resp.Body.Close()
	if errResp["error"] != "invalid_code" {
		t.Errorf("expected error field to be 'invalid_code', got %v", errResp["error"])
	}
	// 4. Test POST /api/v1/pair with correct pairing code
	activeCode := mobileSrv.GetPairingCode()
	if len(activeCode) != 6 {
		t.Fatalf("expected 6-digit pairing code, got %s", activeCode)
	}

	pairPayload["code"] = activeCode
	pairBody, _ = json.Marshal(pairPayload)
	resp, err = http.Post(baseURL+"/api/v1/pair", "application/json", bytes.NewReader(pairBody))
	if err != nil {
		t.Fatalf("POST /api/v1/pair failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for correct pairing code, got %d", resp.StatusCode)
	}

	var pairResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&pairResp); err != nil {
		t.Fatalf("failed to decode pair response: %v", err)
	}
	pairData, ok := pairResp.Data.(map[string]any)
	if !ok || pairData["token"] == nil {
		t.Fatalf("expected token in response, got %v", pairResp.Data)
	}
	token := pairData["token"].(string)
	if len(token) != 64 {
		t.Fatalf("expected 64-char hex token, got %s", token)
	}

	// Verify token is in store
	if !mgr.GetUserDataStore().HasMobileToken(token) {
		t.Fatal("expected token to be persisted in UserDataStore")
	}

	// 4b. Legacy mobile: send pairing code as Bearer; desktop auto-issues a token
	legacyReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/items", nil)
	legacyReq.Header.Set("Authorization", "Bearer "+activeCode)
	legacyReq.Header.Set("X-Device-Name", "LegacyPhone")
	resp, err = http.DefaultClient.Do(legacyReq)
	if err != nil {
		t.Fatalf("GET /api/v1/items with pairing code failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for pairing-code bearer, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	legacyFound := false
	for _, tkn := range mgr.GetUserDataStore().ListMobileTokens() {
		if tkn.DeviceName == "LegacyPhone" && tkn.Source == MobileTokenSourcePairing {
			legacyFound = true
		}
	}
	if !legacyFound {
		t.Fatal("expected desktop to auto-create API token from pairing code")
	}

	// 5. Import sample assets for testing list, detail, thumb, original
	samplePNG := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	imported1, err := mgr.ImportFromBase64WithOptions("test_image.png", samplePNG, ImportItemOptions{
		Name: "Test Image",
		Tags: []string{"nature", "mobile"},
	})
	if err != nil {
		t.Fatalf("failed to import test image: %v", err)
	}

	sampleJPG := "iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAFElEQVR42mNk+M9QzwAEjDAGFgYA2y8DCVpS2+QAAAAASUVORK5CYII="
	imported2, err := mgr.ImportFromBase64WithOptions("other.jpg", sampleJPG, ImportItemOptions{
		Name: "Landscape Photo",
		Tags: []string{"travel"},
	})
	if err != nil {
		t.Fatalf("failed to import second image: %v", err)
	}

	// 6. Test GET /api/v1/items with Bearer token
	client := &http.Client{}
	req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/items?limit=10&offset=0", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/items failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var itemsResp MobileItemsResponse
	if err := json.NewDecoder(resp.Body).Decode(&itemsResp); err != nil {
		t.Fatalf("failed to decode items response: %v", err)
	}
	if itemsResp.Total != 2 {
		t.Fatalf("expected 2 items, got %d", itemsResp.Total)
	}
	if len(itemsResp.Items) != 2 {
		t.Fatalf("expected 2 items in list, got %d", len(itemsResp.Items))
	}
	firstItem := itemsResp.Items[0]
	if firstItem.ThumbnailURL == "" || firstItem.OriginalURL == "" {
		t.Fatalf("expected non-empty thumbnail and original URLs: %+v", firstItem)
	}

	// 7. Test query filtering (?q=landscape)
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/items?q=landscape", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/items?q=landscape failed: %v", err)
	}
	defer resp.Body.Close()
	var qResp MobileItemsResponse
	_ = json.NewDecoder(resp.Body).Decode(&qResp)
	if qResp.Total != 1 || qResp.Items[0].ID != imported2.ID {
		t.Fatalf("expected 1 item matching landscape (%s), got %d", imported2.ID, qResp.Total)
	}

	// 8. Test tag filtering (?tag=nature)
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/items?tag=nature", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/items?tag=nature failed: %v", err)
	}
	defer resp.Body.Close()
	var tagResp MobileItemsResponse
	_ = json.NewDecoder(resp.Body).Decode(&tagResp)
	if tagResp.Total != 1 || tagResp.Items[0].ID != imported1.ID {
		t.Fatalf("expected 1 item matching tag nature (%s), got %d", imported1.ID, tagResp.Total)
	}

	// 9. Test type filtering (?type=image)
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/items?type=image", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/items?type=image failed: %v", err)
	}
	defer resp.Body.Close()
	var typeResp MobileItemsResponse
	_ = json.NewDecoder(resp.Body).Decode(&typeResp)
	if typeResp.Total != 2 {
		t.Fatalf("expected 2 image items, got %d", typeResp.Total)
	}

	// 10. Test GET /api/v1/items/{id}
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/items/"+imported1.ID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/items/{id} failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var detailItem Item
	if err := json.NewDecoder(resp.Body).Decode(&detailItem); err != nil {
		t.Fatalf("failed to decode detail item: %v", err)
	}
	if detailItem.ID != imported1.ID || detailItem.Name != "Test Image" {
		t.Fatalf("expected detail item for %s, got %+v", imported1.ID, detailItem)
	}

	// 11. Test GET /api/v1/thumbs/{id}
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/thumbs/"+imported1.ID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/thumbs/{id} failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for thumbnail, got %d", resp.StatusCode)
	}
	thumbData, err := io.ReadAll(resp.Body)
	if err != nil || len(thumbData) == 0 {
		t.Fatalf("expected non-empty thumbnail data")
	}

	// 12. Test GET /api/v1/originals/{id} with Range request
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/originals/"+imported1.ID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Range", "bytes=0-10")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/originals/{id} with Range failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 206 Partial Content or 200, got %d", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusPartialContent {
		if resp.Header.Get("Content-Range") == "" {
			t.Errorf("expected Content-Range header for Range request")
		}
	}

	// 12a. Test GET /api/v1/tags
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/tags", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/tags failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for tags, got %d", resp.StatusCode)
	}
	var tagsList []Tag
	if err := json.NewDecoder(resp.Body).Decode(&tagsList); err != nil {
		t.Fatalf("failed to decode tags response: %v", err)
	}
	if len(tagsList) == 0 {
		t.Errorf("expected tags list to contain at least the default tag or item tags")
	}

	// 12b. Test GET /api/v1/folders
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/folders", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/folders failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for folders, got %d", resp.StatusCode)
	}
	var foldersList []Folder
	if err := json.NewDecoder(resp.Body).Decode(&foldersList); err != nil {
		t.Fatalf("failed to decode folders response: %v", err)
	}

	// 12c. Test GET /api/v1/colors
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/colors", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/colors failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for colors, got %d", resp.StatusCode)
	}
	var colorsList []string
	if err := json.NewDecoder(resp.Body).Decode(&colorsList); err != nil {
		t.Fatalf("failed to decode colors response: %v", err)
	}

	// 12d. Test GET /api/v1/items with tag, folder, and color filters
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/items?tag=nature", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/items?tag=sample-tag failed: %v, status %d", err, resp.StatusCode)
	}
	var tagFilteredResp MobileItemsResponse
	_ = json.NewDecoder(resp.Body).Decode(&tagFilteredResp)
	resp.Body.Close()
	if tagFilteredResp.Total != 1 {
		t.Errorf("expected 1 item with tag nature, got %d", tagFilteredResp.Total)
	}
	// 13. Test Service RPC methods for desktop integration
	svc := NewService(mgr)
	srvStatus, err := svc.GetMobileServerStatus()
	if err != nil {
		t.Fatalf("GetMobileServerStatus failed: %v", err)
	}
	if !srvStatus.Running || !srvStatus.Enabled {
		t.Errorf("expected mobile server to be running and enabled: %+v", srvStatus)
	}
	if srvStatus.PairedDevices != 2 {
		t.Errorf("expected 2 paired devices, got %d", srvStatus.PairedDevices)
	}
	if len(srvStatus.Devices) != 2 {
		t.Fatalf("expected 2 devices in status, got %d", len(srvStatus.Devices))
	}
	names := map[string]bool{}
	for _, d := range srvStatus.Devices {
		names[d.Name] = true
	}
	if !names["TestPhone"] || !names["LegacyPhone"] {
		t.Errorf("expected TestPhone and LegacyPhone, got %+v", names)
	}

	created, err := svc.CreateMobileAPIToken("CI Token")
	if err != nil {
		t.Fatalf("CreateMobileAPIToken failed: %v", err)
	}
	if created == nil || len(created.Token) != 64 {
		t.Fatalf("expected 64-char API token, got %+v", created)
	}
	if !mgr.GetUserDataStore().HasMobileToken(created.Token) {
		t.Fatal("expected API token to be persisted")
	}
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/items", nil)
	req.Header.Set("Authorization", "Bearer "+created.Token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/items with API token failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with API token, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	devices, err := svc.ListMobileDevices()
	if err != nil {
		t.Fatalf("ListMobileDevices failed: %v", err)
	}
	if len(devices) != 3 {
		t.Fatalf("expected 3 devices, got %d", len(devices))
	}
	if err := svc.RevokeMobileDevice(created.ID); err != nil {
		t.Fatalf("RevokeMobileDevice failed: %v", err)
	}
	if mgr.GetUserDataStore().HasMobileToken(created.Token) {
		t.Fatal("expected API token to be revoked")
	}

	// Test code regeneration
	oldCode := srvStatus.PairingCode
	newCode, err := svc.RegenerateMobilePairingCode()
	if err != nil {
		t.Fatalf("RegenerateMobilePairingCode failed: %v", err)
	}
	if len(newCode) != 6 {
		t.Fatalf("expected 6-digit code, got %s", newCode)
	}
	_ = oldCode

	// Test disabling and enabling mobile server
	if err := svc.SetMobileServerEnabled(false); err != nil {
		t.Fatalf("SetMobileServerEnabled(false) failed: %v", err)
	}
	if mobileSrv.IsRunning() {
		t.Errorf("expected mobile server to be stopped")
	}
	if err := svc.SetMobileServerEnabled(true); err != nil {
		t.Fatalf("SetMobileServerEnabled(true) failed: %v", err)
	}
	if !mobileSrv.IsRunning() {
		t.Errorf("expected mobile server to be running again")
	}
	port = mobileSrv.GetPort()
	baseURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	// Test GetMobilePairingURL
	pairingURL, err := svc.GetMobilePairingURL()
	if err != nil {
		t.Fatalf("GetMobilePairingURL failed: %v", err)
	}
	if !strings.HasPrefix(pairingURL, "bowerbird://pair?data=") {
		t.Fatalf("expected bowerbird://pair?data= prefix, got %s", pairingURL)
	}
	// 14. Test WebSocket connection and events
	wsCtx, wsCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer wsCancel()
	wsURL := fmt.Sprintf("ws://127.0.0.1:%d/api/v1/ws?token=%s", port, token)
	wsConn, _, wsErr := websocket.Dial(wsCtx, wsURL, nil)
	if wsErr != nil {
		t.Fatalf("WebSocket connection failed: %v", wsErr)
	}
	defer wsConn.Close(websocket.StatusNormalClosure, "test done")

	// Trigger library creation on desktop: mobile must NOT follow/receive library_changed
	secondLib, err := mgr.CreateLibrary(tempDir, "SecondLib")
	if err != nil {
		t.Fatalf("failed to create second library: %v", err)
	}
	_ = secondLib

	// 15. Test GET /api/v1/libraries
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/libraries", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/libraries failed: %v, status %d", err, resp.StatusCode)
	}
	var libsResp struct {
		Libraries []MobileLibraryEntry `json:"libraries"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&libsResp)
	resp.Body.Close()
	if len(libsResp.Libraries) < 2 {
		t.Errorf("expected at least 2 libraries, got %d", len(libsResp.Libraries))
	}

	// 16. Test POST /api/v1/libraries/switch (mobile switches to first library; desktop must NOT follow)
	switchPayload, _ := json.Marshal(map[string]string{
		"path": info.Path,
	})
	req, _ = http.NewRequest(http.MethodPost, baseURL+"/api/v1/libraries/switch", bytes.NewReader(switchPayload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/libraries/switch failed: %v, status %d", err, resp.StatusCode)
	}
	resp.Body.Close()

	if mgr.GetActiveLibraryPath() != secondLib.Path {
		t.Errorf("expected desktop active library to remain %s, got %s", secondLib.Path, mgr.GetActiveLibraryPath())
	}

	// Verify GET /api/v1/libraries reports mobile's selected library as active
	req, _ = http.NewRequest(http.MethodGet, baseURL+"/api/v1/libraries", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/libraries after switch failed: %v, status %d", err, resp.StatusCode)
	}
	_ = json.NewDecoder(resp.Body).Decode(&libsResp)
	resp.Body.Close()
	var mobileActivePath string
	for _, lib := range libsResp.Libraries {
		if lib.IsActive {
			mobileActivePath = lib.Path
			break
		}
	}
	if mobileActivePath != info.Path {
		t.Errorf("expected mobile active library to be %s, got %s", info.Path, mobileActivePath)
	}

	// 17. Test POST /api/v1/upload multipart upload
	var uploadBuf bytes.Buffer
	mw := multipart.NewWriter(&uploadBuf)
	filePart, err := mw.CreateFormFile("file", "uploaded_photo.png")
	if err != nil {
		t.Fatalf("failed to create multipart file part: %v", err)
	}
	pngBytes, _ := hex.DecodeString("89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d49444154789c6360606060000000050001a7e48b520000000049454e44ae426082")
	_, _ = filePart.Write(pngBytes)
	mw.Close()

	req, _ = http.NewRequest(http.MethodPost, baseURL+"/api/v1/upload", &uploadBuf)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err = client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/upload failed: %v, status %d", err, resp.StatusCode)
	}
	var uploadResp struct {
		Status string `json:"status"`
		Count  int    `json:"count"`
		Items  []Item `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&uploadResp)
	resp.Body.Close()
	if uploadResp.Status != "success" || uploadResp.Count != 1 {
		t.Errorf("expected upload success with 1 item, got status %s count %d", uploadResp.Status, uploadResp.Count)
	}

	// Read ws event for items_updated
	_, msg, err := wsConn.Read(wsCtx)
	if err != nil {
		t.Fatalf("failed to read items_updated ws event: %v", err)
	}
	var itemsEv map[string]any
	_ = json.Unmarshal(msg, &itemsEv)
	if itemsEv["event"] != "items_updated" {
		t.Errorf("expected items_updated event, got %v", itemsEv["event"])
	}

	// 18. Test SetMobileAllowedNetworks and discovery filtering
	if err := svc.SetMobileAllowedNetworks([]string{"en0"}); err != nil {
		t.Fatalf("SetMobileAllowedNetworks failed: %v", err)
	}
	updatedStatus, err := svc.GetMobileServerStatus()
	if err != nil {
		t.Fatalf("GetMobileServerStatus failed: %v", err)
	}
	if len(updatedStatus.AllowedNetworks) != 1 || updatedStatus.AllowedNetworks[0] != "en0" {
		t.Errorf("expected allowedNetworks [en0], got %v", updatedStatus.AllowedNetworks)
	}
}

func TestMobileWebSocketItemsUpdatedCoverage(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mobile_ws_cov_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tempDir, "userdata"))

	mgr := NewLibraryManager()
	defer func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
	}()

	info, err := mgr.CreateLibrary(tempDir, "WSCovLib")
	if err != nil || info == nil {
		t.Fatalf("failed to create library: %v", err)
	}

	mobileSrv := mgr.GetMobileServer()
	if mobileSrv == nil {
		t.Fatal("expected non-nil mobile server")
	}

	port := mobileSrv.GetPort()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	// Pair to obtain valid token
	pairPayload, _ := json.Marshal(map[string]string{
		"code":       mobileSrv.GetPairingCode(),
		"deviceName": "WSTester",
	})
	resp, err := http.Post(baseURL+"/api/v1/pair", "application/json", bytes.NewReader(pairPayload))
	if err != nil {
		t.Fatalf("pair request failed: %v", err)
	}
	var pairResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&pairResp); err != nil {
		t.Fatalf("failed to decode pair response: %v", err)
	}
	resp.Body.Close()
	pairData, ok := pairResp.Data.(map[string]any)
	if !ok || pairData["token"] == nil {
		t.Fatalf("expected token in response, got %v", pairResp.Data)
	}
	token := pairData["token"].(string)

	// Connect websocket
	wsURL := fmt.Sprintf("ws://127.0.0.1:%d/api/v1/ws?token=%s", port, token)
	wsConn, _, err := websocket.Dial(context.Background(), wsURL, nil)
	if err != nil {
		t.Fatalf("failed to connect ws: %v", err)
	}
	defer wsConn.Close(websocket.StatusNormalClosure, "done")

	readNextItemsUpdated := func(actionName string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		for {
			_, msg, rErr := wsConn.Read(ctx)
			if rErr != nil {
				t.Fatalf("[%s] failed to read ws event: %v", actionName, rErr)
			}
			var ev map[string]any
			if err := json.Unmarshal(msg, &ev); err != nil {
				t.Fatalf("[%s] failed to parse ws event: %v", actionName, err)
			}
			if ev["event"] == "items_updated" {
				return
			}
			// Skip any other unexpected broadcast events (e.g. initial library events)
		}
	}

	// 1. Create a test image item directly
	testImgPath := filepath.Join(tempDir, "sample.png")
	pngBytes, _ := hex.DecodeString("89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d49444154789c6360606060000000050001a7e48b520000000049454e44ae426082")
	if err := os.WriteFile(testImgPath, pngBytes, 0644); err != nil {
		t.Fatalf("failed to write test img: %v", err)
	}

	imported, err := mgr.ImportFiles([]string{testImgPath})
	if err != nil || len(imported) == 0 {
		t.Fatalf("failed to import test file: %v", err)
	}
	item := imported[0]
	readNextItemsUpdated("ImportFiles")

	// 2. Test UpdateItemDetails
	_, err = mgr.UpdateItemDetails(item.ID, "updated note test", "https://example.com", 5, "updated prompt")
	if err != nil {
		t.Fatalf("UpdateItemDetails failed: %v", err)
	}
	readNextItemsUpdated("UpdateItemDetails")

	// 3. Test MoveToTrash
	if err := mgr.MoveToTrash(item.ID); err != nil {
		t.Fatalf("MoveToTrash failed: %v", err)
	}
	readNextItemsUpdated("MoveToTrash")

	// 4. Test RestoreFromTrash
	if err := mgr.RestoreFromTrash(item.ID); err != nil {
		t.Fatalf("RestoreFromTrash failed: %v", err)
	}
	readNextItemsUpdated("RestoreFromTrash")
}

func TestMobileDeleteItem(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mobile_delete_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tempDir, "userdata"))

	mgr := NewLibraryManager()
	defer func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
	}()

	if _, err := mgr.CreateLibrary(tempDir, "DeleteTestLib"); err != nil {
		t.Fatalf("failed to create library: %v", err)
	}

	mobileSrv := mgr.GetMobileServer()
	if mobileSrv == nil {
		t.Fatal("expected non-nil mobile server")
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", mobileSrv.GetPort())

	pairPayload, _ := json.Marshal(map[string]string{
		"code":       mobileSrv.GetPairingCode(),
		"deviceName": "DeleteTester",
	})
	resp, err := http.Post(baseURL+"/api/v1/pair", "application/json", bytes.NewReader(pairPayload))
	if err != nil {
		t.Fatalf("pair request failed: %v", err)
	}
	var pairResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&pairResp); err != nil {
		t.Fatalf("failed to decode pair response: %v", err)
	}
	resp.Body.Close()
	pairData, _ := pairResp.Data.(map[string]any)
	token, _ := pairData["token"].(string)
	if token == "" {
		t.Fatalf("expected token in pair response, got %v", pairResp.Data)
	}

	samplePNG := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	imported, err := mgr.ImportFromBase64WithOptions("to_delete.png", samplePNG, ImportItemOptions{Name: "To Delete"})
	if err != nil {
		t.Fatalf("failed to import test image: %v", err)
	}

	client := &http.Client{}
	deleteItem := func(id, authToken string) *http.Response {
		t.Helper()
		req, reqErr := http.NewRequest(http.MethodDelete, baseURL+"/api/v1/items/"+id, nil)
		if reqErr != nil {
			t.Fatalf("failed to build DELETE request: %v", reqErr)
		}
		if authToken != "" {
			req.Header.Set("Authorization", "Bearer "+authToken)
		}
		res, reqErr := client.Do(req)
		if reqErr != nil {
			t.Fatalf("DELETE /api/v1/items/%s failed: %v", id, reqErr)
		}
		return res
	}

	// Missing token.
	res := deleteItem(imported.ID, "")
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", res.StatusCode)
	}

	// Unknown item.
	res = deleteItem("does-not-exist", token)
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown item, got %d", res.StatusCode)
	}

	// Successful delete moves the item to trash.
	res = deleteItem(imported.ID, token)
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		t.Fatalf("expected 200 for delete, got %d", res.StatusCode)
	}
	var delResp APIResponse
	if err := json.NewDecoder(res.Body).Decode(&delResp); err != nil {
		t.Fatalf("failed to decode delete response: %v", err)
	}
	res.Body.Close()
	if delResp.Status != "success" {
		t.Errorf("expected success status, got %q", delResp.Status)
	}
	delData, _ := delResp.Data.(map[string]any)
	if delData["id"] != imported.ID {
		t.Errorf("expected deleted id %s, got %v", imported.ID, delData["id"])
	}
	if delData["inTrash"] != true {
		t.Errorf("expected inTrash true, got %v", delData["inTrash"])
	}

	trashed, err := mgr.GetItem(imported.ID)
	if err != nil || trashed == nil {
		t.Fatalf("failed to reload item: %v", err)
	}
	if !trashed.InTrash {
		t.Fatal("expected item to be in trash after DELETE")
	}

	// Second delete is rejected so trashed_folders cannot be clobbered.
	res = deleteItem(imported.ID, token)
	if res.StatusCode != http.StatusConflict {
		res.Body.Close()
		t.Fatalf("expected 409 for already trashed item, got %d", res.StatusCode)
	}
	var conflictResp APIResponse
	if err := json.NewDecoder(res.Body).Decode(&conflictResp); err != nil {
		t.Fatalf("failed to decode conflict response: %v", err)
	}
	res.Body.Close()
	if conflictResp.Code != ErrCodeItemAlreadyTrashed {
		t.Errorf("expected code %s, got %s", ErrCodeItemAlreadyTrashed, conflictResp.Code)
	}

	// Trashed items disappear from the mobile list.
	req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/items?limit=10", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/items failed: %v", err)
	}
	var itemsResp MobileItemsResponse
	if err := json.NewDecoder(res.Body).Decode(&itemsResp); err != nil {
		t.Fatalf("failed to decode items response: %v", err)
	}
	res.Body.Close()
	if itemsResp.Total != 0 || len(itemsResp.Items) != 0 {
		t.Fatalf("expected trashed item to be excluded, got total=%d items=%d", itemsResp.Total, len(itemsResp.Items))
	}

	// Direct second MoveToTrash must stay a no-op (idempotency guard).
	if err := mgr.MoveToTrash(imported.ID); err != nil {
		t.Fatalf("expected idempotent MoveToTrash, got error: %v", err)
	}
}

func TestMobileServerPortSwitch(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mobile_port_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tempDir, "userdata"))

	mgr := NewLibraryManager()
	defer func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
	}()
	if _, err := mgr.CreateLibrary(tempDir, "PortSwitchLib"); err != nil {
		t.Fatalf("failed to create library: %v", err)
	}
	svc := NewService(mgr)
	server := mgr.GetMobileServer()
	oldPort := server.GetPort()

	// Reserve a free port, then release it for the switch.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to reserve port: %v", err)
	}
	newPort := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	if newPort == oldPort {
		t.Skip("allocated port equals the current port")
	}

	if err := svc.SetMobileServerPort(newPort); err != nil {
		t.Fatalf("SetMobileServerPort failed: %v", err)
	}
	if got := server.GetPort(); got != newPort {
		t.Fatalf("expected server port %d, got %d", newPort, got)
	}
	if got := mgr.GetUserDataStore().GetMobileSettings().Port; got != newPort {
		t.Fatalf("expected persisted port %d, got %d", newPort, got)
	}
	status, err := svc.GetMobileServerStatus()
	if err != nil {
		t.Fatalf("GetMobileServerStatus failed: %v", err)
	}
	if status.Port != newPort {
		t.Fatalf("expected status port %d, got %d", newPort, status.Port)
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", newPort)
	resp, err := http.Get(baseURL + "/api/v1/status")
	if err != nil {
		t.Fatalf("GET /api/v1/status on new port failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on new port, got %d", resp.StatusCode)
	}

	if err := svc.SetMobileServerPort(0); err == nil {
		t.Fatal("expected invalid port to be rejected")
	}
	if err := svc.SetMobileServerPort(70000); err == nil {
		t.Fatal("expected out-of-range port to be rejected")
	}

	// A stopped server should still report and persist the configured port so
	// the settings UI does not snap back to the last bound one.
	if err := svc.SetMobileServerEnabled(false); err != nil {
		t.Fatalf("SetMobileServerEnabled(false) failed: %v", err)
	}
	listener, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to reserve stopped port: %v", err)
	}
	stoppedPort := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	if err := svc.SetMobileServerPort(stoppedPort); err != nil {
		t.Fatalf("SetMobileServerPort while stopped failed: %v", err)
	}
	status, err = svc.GetMobileServerStatus()
	if err != nil {
		t.Fatalf("GetMobileServerStatus while stopped failed: %v", err)
	}
	if status.Port != stoppedPort {
		t.Fatalf("expected stopped status port %d, got %d", stoppedPort, status.Port)
	}
	pairingURL, err := svc.GetMobilePairingURL()
	if err != nil {
		t.Fatalf("GetMobilePairingURL while stopped failed: %v", err)
	}
	if !strings.Contains(pairingURL, fmt.Sprintf("%d", stoppedPort)) {
		t.Fatalf("expected pairing URL to contain port %d, got %s", stoppedPort, pairingURL)
	}
}

func TestMobileShareTextURLAndFolder(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(homeDir, ".config"))

	tempDir := t.TempDir()
	mgr := NewLibraryManager()
	defer func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
	}()

	if _, err := mgr.CreateLibrary(tempDir, "ShareTestLib"); err != nil {
		t.Fatalf("CreateLibrary failed: %v", err)
	}
	folder, err := mgr.CreateFolder("TargetFolder", "")
	if err != nil {
		t.Fatalf("CreateFolder failed: %v", err)
	}

	svc := NewService(mgr)
	if !svc.IsMobileShareNotifyEnabled() {
		t.Fatal("expected share notify enabled by default")
	}
	if err := svc.SetMobileShareNotifyEnabled(false); err != nil {
		t.Fatalf("SetMobileShareNotifyEnabled(false) failed: %v", err)
	}
	if svc.IsMobileShareNotifyEnabled() {
		t.Fatal("expected share notify disabled after toggle")
	}

	var resolvedURL string
	var resolvedFolder string
	svc.SetMobileURLImporter(func(rawURL, folderID string) ([]Item, error) {
		resolvedURL = rawURL
		resolvedFolder = folderID
		return []Item{{ID: "url-item-1", Name: "TweetImage.jpg"}}, nil
	})

	mobileSrv := mgr.GetMobileServer()
	if mobileSrv == nil {
		t.Fatal("expected non-nil mobile server")
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", mobileSrv.GetPort())
	pairCode := mobileSrv.GetPairingCode()

	pairBody := fmt.Sprintf(`{"code":"%s","deviceName":"TestPhone"}`, pairCode)
	pairResp, err := http.Post(baseURL+"/api/v1/pair", "application/json", strings.NewReader(pairBody))
	if err != nil {
		t.Fatalf("pair failed: %v", err)
	}
	defer pairResp.Body.Close()
	var pairRes struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(pairResp.Body).Decode(&pairRes); err != nil || pairRes.Data.Token == "" {
		t.Fatalf("expected pair token, err=%v", err)
	}
	token := pairRes.Data.Token

	// 1. Share Twitter/X post text containing URL -> triggers URL importer with folderId
	shareBody := fmt.Sprintf(`{"text":"Look at this post https://x.com/user/status/123456?s=20","subject":"X","folderId":"%s"}`, folder.ID)
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/share/text", strings.NewReader(shareBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/v1/share/text failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var urlShareOut struct {
		Status string `json:"status"`
		Mode   string `json:"mode"`
		Count  int    `json:"count"`
		Items  []Item `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&urlShareOut); err != nil {
		t.Fatalf("decode share/text failed: %v", err)
	}
	if urlShareOut.Mode != "url" || urlShareOut.Count != 1 || len(urlShareOut.Items) != 1 || urlShareOut.Items[0].ID != "url-item-1" {
		t.Fatalf("unexpected url share response: %+v", urlShareOut)
	}
	if resolvedURL != "https://x.com/user/status/123456?s=20" || resolvedFolder != folder.ID {
		t.Fatalf("unexpected importer args: url=%q folder=%q", resolvedURL, resolvedFolder)
	}

	// 2. Share plain text without URL -> saves .txt into folderId and returns item ID
	plainBody := fmt.Sprintf(`{"text":"Just a plain note","subject":"NoteSubject","folderId":"%s"}`, folder.ID)
	req2, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/share/text", strings.NewReader(plainBody))
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("POST /api/v1/share/text plain failed: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for plain text, got %d", resp2.StatusCode)
	}
	var plainOut struct {
		Mode  string `json:"mode"`
		Count int    `json:"count"`
		Items []Item `json:"items"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&plainOut); err != nil {
		t.Fatalf("decode plain share/text failed: %v", err)
	}
	if plainOut.Mode != "text" || plainOut.Count != 1 || len(plainOut.Items) != 1 || plainOut.Items[0].ID == "" {
		t.Fatalf("unexpected plain text share response: %+v", plainOut)
	}
	if len(plainOut.Items[0].Folders) == 0 || plainOut.Items[0].Folders[0] != folder.ID {
		t.Fatalf("expected item assigned to folder %s, got %+v", folder.ID, plainOut.Items[0].Folders)
	}
}
