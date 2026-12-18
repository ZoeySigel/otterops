// Single-namespace rollback helper. The admin config is never used for patches.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"os"
	"strings"
	"time"
)

const ns = "otterops-lab"

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func main() {
	config, err := clientcmd.LoadFromFile(".runtime/kubeconfig")
	check(err)
	c := config.Clusters["k3d-otterops-lab"]
	if c == nil || c.Server != "https://127.0.0.1:16443" || len(c.CertificateAuthorityData) == 0 {
		check(errors.New("not a local lab"))
	}
	token, err := os.ReadFile(".runtime/recovery-token")
	check(err)
	client, err := dynamic.NewForConfig(&rest.Config{Host: c.Server, TLSClientConfig: rest.TLSClientConfig{CAData: c.CertificateAuthorityData}, BearerToken: strings.TrimSpace(string(token))})
	check(err)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	deploy := client.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace(ns)
	current, err := deploy.Get(ctx, "worker", metav1.GetOptions{})
	check(err)
	version := func(o *unstructured.Unstructured) string {
		v, _, _ := unstructured.NestedString(o.Object, "spec", "template", "metadata", "annotations", "otterops/version")
		return v
	}
	if current.GetLabels()["otterops"] != "sandbox" {
		check(errors.New("unmarked deployment"))
	}
	revision := current.GetResourceVersion()
	if len(os.Args) == 1 {
		json.NewEncoder(os.Stdout).Encode(map[string]string{"version": version(current), "revision": revision})
		return
	}
	if len(os.Args) != 3 || os.Args[1] != "approve" || revision != os.Args[2] || version(current) != "broken" {
		check(errors.New("stale or invalid approval"))
	}
	items, _, _ := unstructured.NestedSlice(current.Object, "spec", "template", "spec", "containers")
	if len(items) != 1 {
		check(errors.New("container count"))
	}
	item := items[0].(map[string]any)
	if item["image"] != "otterops-owlet:lab" || item["name"] != "worker" {
		check(errors.New("unexpected worker image"))
	}
	patch, _ := json.Marshal([]map[string]any{
		{"op": "test", "path": "/metadata/resourceVersion", "value": revision},
		{"op": "test", "path": "/spec/template/spec/containers/0/command", "value": []string{"/bin/sh", "-c", "exec sleep 3600"}},
		{"op": "remove", "path": "/spec/template/spec/containers/0/command"},
		{"op": "add", "path": "/spec/template/spec/containers/0/args", "value": []string{"worker"}},
		{"op": "replace", "path": "/spec/template/metadata/annotations/otterops~1version", "value": "stable"},
	})
	updated, err := deploy.Patch(ctx, "worker", types.JSONPatchType, patch, metav1.PatchOptions{})
	check(err)
	watch, err := deploy.Watch(ctx, metav1.ListOptions{FieldSelector: "metadata.name=worker", ResourceVersion: updated.GetResourceVersion()})
	check(err)
	defer watch.Stop()
	for ev := range watch.ResultChan() {
		o, ok := ev.Object.(*unstructured.Unstructured)
		if !ok || o.GetGeneration() != updated.GetGeneration() {
			check(errors.New("concurrent change"))
		}
		get := func(key string) int64 { v, _, _ := unstructured.NestedInt64(o.Object, "status", key); return v }
		if get("observedGeneration") == o.GetGeneration() && get("updatedReplicas") == 1 && get("availableReplicas") == 1 && get("replicas") == 1 {
			fmt.Println("rollout ready; verify business receipt separately")
			return
		}
	}
	check(errors.New("rollout incomplete"))
}
