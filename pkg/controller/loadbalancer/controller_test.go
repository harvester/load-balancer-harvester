package loadbalancer

import (
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/cache"

	ctllbv1 "github.com/harvester/harvester-load-balancer/pkg/generated/controllers/loadbalancer.harvesterhci.io/v1beta1"
	"github.com/harvester/harvester-load-balancer/pkg/lb/servicelb"
	"github.com/harvester/harvester-load-balancer/pkg/utils"
)

type fakeLBController struct {
	ctllbv1.LoadBalancerController
	keys []string
}

func (f *fakeLBController) Enqueue(namespace, name string) {
	f.keys = append(f.keys, namespace+"/"+name)
}

func Test_enqueueLBOnDelete(t *testing.T) {
	meta := func(labels map[string]string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Namespace: "ns", Name: "lb", Labels: labels}
	}
	owned := map[string]string{servicelb.KeyLabel: utils.ValueTrue}
	tests := []struct {
		name string
		obj  interface{}
		want []string
	}{
		{"lb service", &corev1.Service{ObjectMeta: meta(owned)}, []string{"ns/lb"}},
		{"lb endpointslice", &discoveryv1.EndpointSlice{ObjectMeta: meta(owned)}, []string{"ns/lb"}},
		{"tombstone of lb service", cache.DeletedFinalStateUnknown{Key: "ns/lb", Obj: &corev1.Service{ObjectMeta: meta(owned)}}, []string{"ns/lb"}},
		{"unlabelled service", &corev1.Service{ObjectMeta: meta(nil)}, nil},
		{"label false", &corev1.Service{ObjectMeta: meta(map[string]string{servicelb.KeyLabel: "false"})}, nil},
		{"tombstone without object", cache.DeletedFinalStateUnknown{Key: "ns/lb"}, nil},
		{"wrong type", "ns/lb", nil},
		{"nil", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lbc := &fakeLBController{}
			h := enqueueLBOnDelete(lbc)
			// add and update must not enqueue, only delete does
			h.OnAdd(tt.obj, false)
			h.OnUpdate(tt.obj, tt.obj)
			h.OnDelete(tt.obj)
			if !reflect.DeepEqual(lbc.keys, tt.want) {
				t.Errorf("enqueued %v, want %v", lbc.keys, tt.want)
			}
		})
	}
}
