package cliclient

import (
	"context"
	"net/http"
)

const attachmentPoliciesPath = "/api/v1/attachment-policies"

// AttachmentPolicy is one approved physical binding, in the daemon's wire form.
type AttachmentPolicy struct {
	Interface    string   `json:"interface"`
	Mode         string   `json:"mode"`
	AccessVLAN   uint16   `json:"accessVlan,omitempty"`
	AllowedVLANs []uint16 `json:"allowedVlans,omitempty"`
}

type attachmentPoliciesResponse struct {
	Policies []AttachmentPolicy `json:"policies"`
}

// AttachmentPolicies lists the bindings the daemon approves.
func (c *Client) AttachmentPolicies(ctx context.Context) ([]AttachmentPolicy, error) {
	var response attachmentPoliciesResponse
	if err := c.get(ctx, attachmentPoliciesPath, &response); err != nil {
		return nil, err
	}
	return response.Policies, nil
}

// ApproveAttachment asks the daemon to approve and record one binding. Only an
// admin-scoped credential may; anything else is refused with a 403.
func (c *Client) ApproveAttachment(ctx context.Context, policy AttachmentPolicy) error {
	return c.mutate(ctx, http.MethodPost, attachmentPoliciesPath, policy, nil)
}
