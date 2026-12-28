package schema

import (
	"net/url"
	"regexp"
	"strings"
)

type Storage struct{ S3 S3 }
type S3 struct{ Endpoint, Region, Bucket, Prefix string }

var bucketName = regexp.MustCompile("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")
var regionName = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$")
var prefixName = regexp.MustCompile("^([a-zA-Z0-9_-]+/)+$")

func (s S3) validate() error {
	if !bucketName.MatchString(s.Bucket) || strings.Contains(s.Bucket, "..") {
		return invalid("storage.s3.bucket", "expected a bucket name")
	}
	if !regionName.MatchString(s.Region) {
		return invalid("storage.s3.region", "expected a region")
	}
	if s.Prefix != "" && (!prefixName.MatchString(s.Prefix) || len(s.Prefix) > 512) {
		return invalid("storage.s3.prefix", "expected slash-terminated path segments")
	}
	if s.Endpoint != "" {
		u, err := url.Parse(s.Endpoint)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" || u.Scheme != "https" && u.Scheme != "http" {
			return invalid("storage.s3.endpoint", "expected an HTTP(S) origin without credentials")
		}
	}
	return nil
}
