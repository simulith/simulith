package ec2

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
)

type catalogAMI struct {
	ImageID         string
	Name            string
	Description     string
	OwnerID         string
	Architecture    string
	RootDeviceName  string
	Virtualization  string
	State           string
	Public          bool
}

func builtinCatalogAMIs(region string) []catalogAMI {
	owner := "amazon"
	return []catalogAMI{
		{
			ImageID:        "ami-0c02fb55956c7d316",
			Name:           "simulith-amazon-linux-2023",
			Description:    "Simulith local catalog — maps to SSH sidecar (default docker image)",
			OwnerID:        owner,
			Architecture:   "x86_64",
			RootDeviceName: "/dev/xvda",
			Virtualization: "hvm",
			State:          "available",
			Public:         true,
		},
		{
			ImageID:        "ami-0123456789abcdef0",
			Name:           "simulith-verify-ami",
			Description:    "simulith verify ec2 default ImageId",
			OwnerID:        owner,
			Architecture:   "x86_64",
			RootDeviceName: "/dev/xvda",
			Virtualization: "hvm",
			State:          "available",
			Public:         true,
		},
		{
			ImageID:        "ami-local",
			Name:           "simulith-local-ssh",
			Description:    "Minimal local AMI alias",
			OwnerID:        "000000000000",
			Architecture:   "x86_64",
			RootDeviceName: "/dev/xvda",
			Virtualization: "hvm",
			State:          "available",
			Public:         false,
		},
	}
}

func catalogAMIsForRegion(region string) []catalogAMI {
	out := append([]catalogAMI{}, builtinCatalogAMIs(region)...)
	amiMapOnce.Do(loadAMIMapFromEnv)
	for id := range amiMap {
		if id == "" {
			continue
		}
		out = append(out, syntheticCatalogAMI(id, region))
	}
	return out
}

func syntheticCatalogAMI(imageID, region string) catalogAMI {
	_ = region
	return catalogAMI{
		ImageID:        imageID,
		Name:           "simulith-mapped-" + strings.TrimPrefix(imageID, "ami-"),
		Description:    "AMI mapped via SIMULITH_EC2_AMI_MAP",
		OwnerID:        "000000000000",
		Architecture:   "x86_64",
		RootDeviceName: "/dev/xvda",
		Virtualization: "hvm",
		State:          "available",
		Public:         false,
	}
}

func (h *Handler) describeImages(w http.ResponseWriter, values url.Values) {
	imageIDs := memberValues(values, "ImageId")
	filters := parseFilters(values)
	if extra := filterIDs(filters, "image-id"); len(extra) > 0 {
		imageIDs = append(imageIDs, extra...)
	}
	owners := memberValues(values, "Owner")
	catalog := catalogAMIsForRegion(h.Region)

	var matched []catalogAMI
	if len(imageIDs) > 0 {
		byID := map[string]catalogAMI{}
		for _, a := range catalog {
			byID[a.ImageID] = a
		}
		for _, id := range imageIDs {
			if a, ok := byID[id]; ok {
				matched = append(matched, a)
				continue
			}
			if strings.HasPrefix(id, "ami-") {
				matched = append(matched, syntheticCatalogAMI(id, h.Region))
			}
		}
	} else {
		for _, a := range catalog {
			if !amiMatchesFilters(a, filters, owners) {
				continue
			}
			matched = append(matched, a)
		}
	}
	if matched == nil {
		matched = []catalogAMI{}
	}
	xml := make([]queryresp.EC2ImageXML, 0, len(matched))
	for _, a := range matched {
		xml = append(xml, catalogToXML(a, h.Region))
	}
	queryresp.WriteEC2DescribeImages(w, xml)
}

func amiMatchesFilters(a catalogAMI, filters map[string][]string, owners []string) bool {
	if len(owners) > 0 {
		ok := false
		for _, o := range owners {
			o = strings.TrimSpace(o)
			switch strings.ToLower(o) {
			case "amazon", "aws-marketplace":
				if a.OwnerID == "amazon" || a.OwnerID == "137112412989" {
					ok = true
				}
			case "self", "000000000000":
				if a.OwnerID == "000000000000" {
					ok = true
				}
			default:
				if a.OwnerID == o {
					ok = true
				}
			}
		}
		if !ok {
			return false
		}
	}
	if len(filters) == 0 {
		return true
	}
	for name, vals := range filters {
		switch name {
		case "image-id":
			if !stringInSlice(a.ImageID, vals) {
				return false
			}
		case "name":
			if !stringInSlice(a.Name, vals) {
				return false
			}
		case "architecture":
			if !stringInSlice(a.Architecture, vals) {
				return false
			}
		case "state":
			if !stringInSlice(a.State, vals) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func stringInSlice(s string, list []string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func catalogToXML(a catalogAMI, region string) queryresp.EC2ImageXML {
	return queryresp.EC2ImageXML{
		ImageID:               a.ImageID,
		Name:                  a.Name,
		Description:           a.Description,
		State:                 a.State,
		Architecture:          a.Architecture,
		RootDeviceName:        a.RootDeviceName,
		VirtualizationType:    a.Virtualization,
		Public:                a.Public,
		OwnerID:               a.OwnerID,
		EnaSupport:            false,
		Hypervisor:            "xen",
		ImageLocation:         region,
		RootDeviceType:        "ebs",
		PlatformDetails:       "Linux/UNIX",
		UsageOperation:        "RunInstances",
		SriovNetSupport:       "simple",
		BlockDeviceMappings:   []queryresp.EC2BlockDeviceMappingXML{},
	}
}