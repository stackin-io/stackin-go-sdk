package stackin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
)

type multipartPayload struct {
	contentType string
	data        []byte
}

// ImageFile is an image sent as bytes. Name is the file name the API sees;
// ContentType is optional, since the API judges the image by its bytes.
type ImageFile struct {
	Name        string
	ContentType string
	Content     io.Reader
}

// ImageURL is an image the API downloads. Source is manual when empty and
// otherwise manual, nuvemshop, yampi, wix, shopify or woocommerce;
// ExternalReference is the store's own id for the image.
type ImageURL struct {
	URL               string
	Source            string
	ExternalReference string
	IsPrimary         bool
}

func (i *Items) imagesPath(itemID string, rest ...string) (string, error) {
	escaped, err := segment(itemID)
	if err != nil {
		return "", err
	}

	path := "/items/" + escaped + "/images"

	for _, part := range rest {
		escapedPart, err := segment(part)
		if err != nil {
			return "", err
		}

		path += "/" + escapedPart
	}

	return path, nil
}

// Images returns the item's gallery: Enabled, the limits and Data, the list
// of images in order. Every image URL is signed for one hour, so read the
// item again instead of storing it. Needs product:read or service:read by
// the item's kind.
func (i *Items) Images(itemID string) (map[string]any, error) {
	path, err := i.imagesPath(itemID)
	if err != nil {
		return nil, err
	}

	return i.request(http.MethodGet, path, nil, nil)
}

// AddImage sends an image file. created is true for the API's 201 and false
// for its 200, the image the item already had. The first image of an item
// becomes its primary. Needs product:write or service:write; a gallery that
// is full is a *ItemImageLimitReachedError and one that is off a
// *ItemImagesUnavailableError. Type, size and dimensions are the API's to
// judge. The content is read whole into memory before it is sent, so pass a
// reader for one image, not for an unbounded stream.
func (i *Items) AddImage(itemID string, file ImageFile, isPrimary bool) (image map[string]any, created bool, err error) {
	path, err := i.imagesPath(itemID)
	if err != nil {
		return nil, false, err
	}

	if file.Content == nil {
		return nil, false, &InvoiceError{Message: "image content is required"}
	}

	content, err := io.ReadAll(file.Content)
	if err != nil {
		return nil, false, &InvoiceError{Message: "could not read the image: " + err.Error()}
	}

	name := file.Name

	if name == "" {
		name = "image"
	}

	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)

	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))

	if file.ContentType != "" {
		header.Set("Content-Type", file.ContentType)
	} else {
		header.Set("Content-Type", "application/octet-stream")
	}

	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, false, err
	}

	if _, err := part.Write(content); err != nil {
		return nil, false, err
	}

	if err := writer.WriteField("is_primary", strconv.FormatBool(isPrimary)); err != nil {
		return nil, false, err
	}

	if err := writer.Close(); err != nil {
		return nil, false, err
	}

	payload := &multipartPayload{contentType: writer.FormDataContentType(), data: buffer.Bytes()}

	return i.saveImage(path, payload)
}

// AddImageURL asks the API to download an image: https, port 443, a public
// address, up to 3 redirects. created is true for the 201 and false for the
// 200, the image the item already had (the same Source and
// ExternalReference count as the same image). Sending is limited to 120
// requests per minute per company, a *RateLimitedError beyond that.
func (i *Items) AddImageURL(itemID string, image ImageURL) (saved map[string]any, created bool, err error) {
	path, err := i.imagesPath(itemID, "url")
	if err != nil {
		return nil, false, err
	}
	if image.URL == "" {
		return nil, false, &InvoiceError{Message: "image url is required"}
	}

	source := image.Source
	if source == "" {
		source = "manual"
	}

	body := map[string]any{
		"url":        image.URL,
		"source":     source,
		"is_primary": image.IsPrimary,
	}
	if image.ExternalReference != "" {
		body["external_reference"] = image.ExternalReference
	}

	return i.saveImage(path, body)
}

func (i *Items) saveImage(path string, payload any) (map[string]any, bool, error) {
	raw, status, err := i.sendStatus(http.MethodPost, path, payload, nil)
	if err != nil {
		return nil, false, err
	}

	var image map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &image)
	}
	if result, ok := image["result"].(map[string]any); ok {
		image = result
	}

	return image, status == http.StatusCreated, nil
}

// OrderImages sets the gallery order. imageIDs must hold every image of the
// item once; otherwise the API answers 422 ITEM_IMAGE_ORDER_MISMATCH. The
// primary image does not change. It returns the gallery.
func (i *Items) OrderImages(itemID string, imageIDs []string) (map[string]any, error) {
	path, err := i.imagesPath(itemID, "order")
	if err != nil {
		return nil, err
	}

	return i.request(http.MethodPut, path, map[string]any{"image_ids": imageIDs}, nil)
}

// SetPrimaryImage makes one image the item's primary and returns the
// gallery.
func (i *Items) SetPrimaryImage(itemID, imageID string) (map[string]any, error) {
	path, err := i.imagesPath(itemID, imageID, "primary")
	if err != nil {
		return nil, err
	}

	return i.request(http.MethodPut, path, nil, nil)
}

// DeleteImage removes an image. Removing the primary promotes the next one.
// The API answers 204 with no body.
func (i *Items) DeleteImage(itemID, imageID string) error {
	path, err := i.imagesPath(itemID, imageID)
	if err != nil {
		return err
	}

	_, err = i.send(http.MethodDelete, path, nil, nil)

	return err
}
