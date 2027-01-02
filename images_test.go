package stackin

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const imageID = "9d2f7c11-6a3e-4b58-9c0d-1e4a8b7f2c65"

func TestItemsImagesReadsTheGallery(t *testing.T) {
	items, seen := newItems(t, http.StatusOK, map[string]any{"enabled": true, "max_images": 10, "data": []any{}})

	gallery, err := items.Images(itemID)
	if err != nil {
		t.Fatal(err)
	}

	got := (*seen)[0]
	if got.Method != http.MethodGet || got.Path != "/api/v1/items/"+itemID+"/images" {
		t.Errorf("%s %s", got.Method, got.Path)
	}
	if gallery["enabled"] != true {
		t.Errorf("gallery %v", gallery)
	}
}

func TestItemsAddImageSendsMultipart(t *testing.T) {
	items, seen := newItems(t, http.StatusCreated, map[string]any{"id": imageID, "is_primary": true})

	image, created, err := items.AddImage(itemID, ImageFile{
		Name:        "front.png",
		ContentType: "image/png",
		Content:     strings.NewReader("png-bytes"),
	}, true)
	if err != nil {
		t.Fatal(err)
	}

	if !created || image["id"] != imageID {
		t.Errorf("created %v image %v", created, image)
	}

	got := (*seen)[0]
	if got.Method != http.MethodPost || got.Path != "/api/v1/items/"+itemID+"/images" {
		t.Errorf("%s %s", got.Method, got.Path)
	}

	mediaType, params, err := mime.ParseMediaType(got.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		t.Fatalf("content type %q", got.Header.Get("Content-Type"))
	}

	reader := multipart.NewReader(strings.NewReader(got.Raw), params["boundary"])
	fields := map[string]string{}
	filenames := map[string]string{}
	partTypes := map[string]string{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(part)
		fields[part.FormName()] = string(data)
		filenames[part.FormName()] = part.FileName()
		partTypes[part.FormName()] = part.Header.Get("Content-Type")
	}

	if fields["file"] != "png-bytes" || filenames["file"] != "front.png" || partTypes["file"] != "image/png" {
		t.Errorf("file part %q %q %q", fields["file"], filenames["file"], partTypes["file"])
	}
	if fields["is_primary"] != "true" {
		t.Errorf("is_primary %q", fields["is_primary"])
	}
}

func TestItemsAddImageDefaultsNameAndType(t *testing.T) {
	items, seen := newItems(t, http.StatusCreated, map[string]any{"id": imageID})

	if _, _, err := items.AddImage(itemID, ImageFile{Content: strings.NewReader("x")}, false); err != nil {
		t.Fatal(err)
	}

	got := (*seen)[0]
	_, params, err := mime.ParseMediaType(got.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}

	reader := multipart.NewReader(strings.NewReader(got.Raw), params["boundary"])
	fields := map[string]string{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}

		data, _ := io.ReadAll(part)
		fields[part.FormName()] = string(data)
		if part.FormName() == "file" && (part.FileName() != "image" || part.Header.Get("Content-Type") != "application/octet-stream") {
			t.Errorf("file part %q %q", part.FileName(), part.Header.Get("Content-Type"))
		}
	}

	if fields["file"] != "x" || fields["is_primary"] != "false" {
		t.Errorf("fields %v", fields)
	}
}

func TestItemsAddImageAnswers200AsNotCreated(t *testing.T) {
	items, _ := newItems(t, http.StatusOK, map[string]any{"id": imageID})

	image, created, err := items.AddImage(itemID, ImageFile{Content: strings.NewReader("x")}, false)
	if err != nil {
		t.Fatal(err)
	}
	if created || image["id"] != imageID {
		t.Errorf("created %v image %v", created, image)
	}
}

func TestItemsAddImageRequiresContent(t *testing.T) {
	items, seen := newItems(t, http.StatusCreated, map[string]any{})

	_, _, err := items.AddImage(itemID, ImageFile{Name: "a.png"}, false)

	var invoiceErr *InvoiceError
	if !errors.As(err, &invoiceErr) || len(*seen) != 0 {
		t.Errorf("err %v seen %d", err, len(*seen))
	}
}

func TestItemsAddImageURLSendsTheBody(t *testing.T) {
	items, seen := newItems(t, http.StatusCreated, map[string]any{"id": imageID})

	_, created, err := items.AddImageURL(itemID, ImageURL{
		URL:               "https://cdn.example.com/a.jpg",
		Source:            "nuvemshop",
		ExternalReference: "img-7",
		IsPrimary:         true,
	})
	if err != nil {
		t.Fatal(err)
	}

	got := (*seen)[0]
	if !created || got.Method != http.MethodPost || got.Path != "/api/v1/items/"+itemID+"/images/url" {
		t.Errorf("created %v %s %s", created, got.Method, got.Path)
	}

	want := map[string]any{
		"url":                "https://cdn.example.com/a.jpg",
		"source":             "nuvemshop",
		"external_reference": "img-7",
		"is_primary":         true,
	}
	if !reflect.DeepEqual(got.Body, want) {
		t.Errorf("body %v", got.Body)
	}
}

func TestItemsAddImageURLDefaultsTheSourceAndOmitsTheReference(t *testing.T) {
	items, seen := newItems(t, http.StatusOK, map[string]any{"id": imageID})

	_, created, err := items.AddImageURL(itemID, ImageURL{URL: "https://cdn.example.com/a.jpg"})
	if err != nil {
		t.Fatal(err)
	}

	body := (*seen)[0].Body
	if created || body["source"] != "manual" || body["is_primary"] != false {
		t.Errorf("created %v body %v", created, body)
	}
	if _, ok := body["external_reference"]; ok {
		t.Errorf("reference sent: %v", body)
	}
}

func TestItemsAddImageURLRequiresTheURL(t *testing.T) {
	items, seen := newItems(t, http.StatusCreated, map[string]any{})

	if _, _, err := items.AddImageURL(itemID, ImageURL{}); err == nil || len(*seen) != 0 {
		t.Errorf("err %v seen %d", err, len(*seen))
	}
}

func TestItemsOrderImagesSendsTheIDs(t *testing.T) {
	items, seen := newItems(t, http.StatusOK, map[string]any{"data": []any{}})

	if _, err := items.OrderImages(itemID, []string{"b", "a"}); err != nil {
		t.Fatal(err)
	}

	got := (*seen)[0]
	if got.Method != http.MethodPut || got.Path != "/api/v1/items/"+itemID+"/images/order" {
		t.Errorf("%s %s", got.Method, got.Path)
	}
	if !reflect.DeepEqual(got.Body["image_ids"], []any{"b", "a"}) {
		t.Errorf("body %v", got.Body)
	}
}

func TestItemsSetPrimaryImage(t *testing.T) {
	items, seen := newItems(t, http.StatusOK, map[string]any{"data": []any{}})

	if _, err := items.SetPrimaryImage(itemID, imageID); err != nil {
		t.Fatal(err)
	}

	got := (*seen)[0]
	if got.Method != http.MethodPut || got.Path != "/api/v1/items/"+itemID+"/images/"+imageID+"/primary" || got.Raw != "" {
		t.Errorf("%s %s %q", got.Method, got.Path, got.Raw)
	}
}

func TestItemsDeleteImageAcceptsNoContent(t *testing.T) {
	items, seen := newItems(t, http.StatusNoContent, nil)

	if err := items.DeleteImage(itemID, imageID); err != nil {
		t.Fatal(err)
	}

	got := (*seen)[0]
	if got.Method != http.MethodDelete || got.Path != "/api/v1/items/"+itemID+"/images/"+imageID {
		t.Errorf("%s %s", got.Method, got.Path)
	}
}

func TestItemsImagesEscapeTheSegmentsAndRefuseDots(t *testing.T) {
	items, seen := newItems(t, http.StatusOK, map[string]any{})

	if _, err := items.Images("a/b"); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].Path; got != "/api/v1/items/a%2Fb/images" {
		t.Errorf("path %s", got)
	}

	if _, err := items.Images(".."); err == nil {
		t.Error("dot segment accepted")
	}
	if _, err := items.SetPrimaryImage(itemID, ".."); err == nil {
		t.Error("dot image id accepted")
	}
	if err := items.DeleteImage(itemID, ""); err == nil {
		t.Error("empty image id accepted")
	}
	if len(*seen) != 1 {
		t.Errorf("requests %d", len(*seen))
	}
}

func TestItemsImageErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		code   string
		check  func(error) bool
	}{
		{"not found", http.StatusNotFound, "ITEM_IMAGE_NOT_FOUND", func(err error) bool {
			var target *ItemImageNotFoundError
			return errors.As(err, &target)
		}},
		{"limit", http.StatusConflict, "ITEM_IMAGE_LIMIT_REACHED", func(err error) bool {
			var target *ItemImageLimitReachedError
			return errors.As(err, &target)
		}},
		{"unavailable", http.StatusServiceUnavailable, "ITEM_IMAGES_UNAVAILABLE", func(err error) bool {
			var target *ItemImagesUnavailableError
			return errors.As(err, &target)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items, _ := newItems(t, tc.status, map[string]any{"detail": map[string]any{"code": tc.code, "message": "no"}})

			_, err := items.Images(itemID)

			var apiErr *APIError
			if !tc.check(err) || !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status {
				t.Errorf("err %#v", err)
			}
		})
	}
}

func TestItemsImageRefusalsStayAPIErrorWithTheCode(t *testing.T) {
	for _, code := range []string{"ITEM_IMAGE_UNSUPPORTED_TYPE", "ITEM_IMAGE_ORDER_MISMATCH", "ITEM_IMAGE_URL_REFUSED"} {
		items, _ := newItems(t, http.StatusUnprocessableEntity, map[string]any{"detail": map[string]any{"code": code}})

		_, _, err := items.AddImageURL(itemID, ImageURL{URL: "https://x.test/a.png"})

		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Code != code {
			t.Errorf("%s: err %#v", code, err)
		}
	}
}

func TestItemsImagesForCompanyHeader(t *testing.T) {
	items, seen := newItems(t, http.StatusOK, map[string]any{})

	if _, err := items.ForCompany("co-1").Images(itemID); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].Header.Get("X-Stackin-Company"); got != "co-1" {
		t.Errorf("company %q", got)
	}
}
