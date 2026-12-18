package loadbalancer

import (
	"strings"
	"testing"

	lbv1 "github.com/harvester/harvester-load-balancer/pkg/apis/loadbalancer.harvesterhci.io/v1beta1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	kubevirtv1 "kubevirt.io/api/core/v1"

	"github.com/harvester/harvester-load-balancer/pkg/generated/clientset/versioned/fake"
	"github.com/harvester/harvester-load-balancer/pkg/utils"
	"github.com/harvester/harvester-load-balancer/pkg/utils/fakeclients"
)

func TestCheckListeners(t *testing.T) {
	tests := []struct {
		name     string
		lb       *lbv1.LoadBalancer
		wantErr  bool
		errorKey string
	}{
		{
			name: "duplicate name",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a"},
						{Name: "a"},
					},
				},
			},
			wantErr: true,
		},
		{
			name: "duplicate port",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", Port: 80},
						{Name: "b", Port: 80},
					},
				},
			},
			wantErr: true,
		},
		{
			name: "duplicate backend port",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80},
						{Name: "b", BackendPort: 80},
					},
				},
			},
			wantErr: true,
		},
		{
			name: "port < 1",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", Port: -1, BackendPort: 80},
					},
				},
			},
			wantErr:  true,
			errorKey: "listener port",
		},
		{
			name: "port > 65535",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "b", Port: 800000, BackendPort: 80},
					},
				},
			},
			wantErr:  true,
			errorKey: "listener port",
		},
		{
			name: "backend port < 1",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", Port: 80, BackendPort: 0},
					},
				},
			},
			wantErr:  true,
			errorKey: "backend port",
		},
		{
			name: "backend port > 65535",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", Port: 80, BackendPort: 65536},
					},
				},
			},
			wantErr:  true,
			errorKey: "backend port",
		},
		{
			name: "right case",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", Port: 80, BackendPort: 80},
						{Name: "b", Port: 81, BackendPort: 81},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "VM-type lb should have listeners defined",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.VM,
				},
			},
			wantErr: true,
		},
		{
			name: "cluster-type lb can have no listeners",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			wantErr: false,
		},
	}

	testsHealtyCheck := []struct {
		name    string
		lb      *lbv1.LoadBalancer
		wantErr bool
	}{
		{
			name: "health check port is not in backend port list",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80, Protocol: corev1.ProtocolTCP},
						{Name: "b", BackendPort: 32, Protocol: corev1.ProtocolUDP},
					},
					HealthCheck: &lbv1.HealthCheck{Port: 99},
				},
			},
			wantErr: true,
		},
		{
			name: "health check protocol is not expected tcp",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80, Protocol: corev1.ProtocolTCP},
						{Name: "b", BackendPort: 32, Protocol: corev1.ProtocolUDP},
					},
					HealthCheck: &lbv1.HealthCheck{Port: 32},
				},
			},
			wantErr: true,
		},
		{
			name: "health check parameter SuccessThreshold is error",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80, Protocol: corev1.ProtocolTCP},
						{Name: "b", BackendPort: 32, Protocol: corev1.ProtocolUDP},
					},
					HealthCheck: &lbv1.HealthCheck{Port: 80, SuccessThreshold: 0},
				},
			},
			wantErr: true,
		},
		{
			name: "health check parameter FailureThreshold is error",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80, Protocol: corev1.ProtocolTCP},
						{Name: "b", BackendPort: 32, Protocol: corev1.ProtocolUDP},
					},
					HealthCheck: &lbv1.HealthCheck{Port: 80, FailureThreshold: 0},
				},
			},
			wantErr: true,
		},
		{
			name: "health check parameter PeriodSeconds is error",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80, Protocol: corev1.ProtocolTCP},
						{Name: "b", BackendPort: 32, Protocol: corev1.ProtocolUDP},
					},
					HealthCheck: &lbv1.HealthCheck{Port: 80, PeriodSeconds: 0},
				},
			},
			wantErr: true,
		},
		{
			name: "health check parameter TimeoutSeconds is error",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80, Protocol: corev1.ProtocolTCP},
						{Name: "b", BackendPort: 32, Protocol: corev1.ProtocolUDP},
					},
					HealthCheck: &lbv1.HealthCheck{Port: 80, TimeoutSeconds: 0},
				},
			},
			wantErr: true,
		},
		{
			name: "health check right case",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80, Protocol: corev1.ProtocolTCP},
						{Name: "b", BackendPort: 32, Protocol: corev1.ProtocolUDP},
					},
					HealthCheck: &lbv1.HealthCheck{Port: 80, SuccessThreshold: 1, FailureThreshold: 1, PeriodSeconds: 1, TimeoutSeconds: 1},
				},
			},
			wantErr: false,
		},
		{
			name: "Cluster type LB may set invalid health check, but it is skipped",
			lb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
					Listeners: []lbv1.Listener{
						{Name: "a", BackendPort: 80, Protocol: corev1.ProtocolTCP},
						{Name: "b", BackendPort: 32, Protocol: corev1.ProtocolUDP},
					},
					HealthCheck: &lbv1.HealthCheck{Port: 32},
				},
			},
			wantErr: false,
		},
	}

	testsIPAM := []struct {
		name    string
		oldLb   *lbv1.LoadBalancer
		newLb   *lbv1.LoadBalancer
		wantErr bool
	}{
		{
			name: "IPAM can't be changed from empty to DHCP",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: "", // defaults to lbv1.Pool
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.DHCP,
				},
			},
			wantErr: true,
		},
		{
			name: "IPAM can't be changed from Pool to DHCP",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.Pool,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.DHCP,
				},
			},
			wantErr: true,
		},
		{
			name: "IPAM can't be changed from DHCP to Pool",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.DHCP,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.Pool,
				},
			},
			wantErr: true,
		},
		{
			name: "IPAM can't be changed from DHCP to empty",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.DHCP,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: "",
				},
			},
			wantErr: true,
		},
		{
			name: "IPAM keeps DHCP",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.DHCP,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.DHCP,
				},
			},
			wantErr: false,
		},
		{
			name: "IPAM keeps Pool",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.Pool,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.Pool,
				},
			},
			wantErr: false,
		},
		{
			name: "IPAM keeps empty",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: "",
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: "",
				},
			},
			wantErr: false,
		},
		{
			name: "IPAM changes from Pool to empty",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.Pool,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: "",
				},
			},
			wantErr: false,
		},
		{
			name: "IPAM changes from empty to Pool",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: "",
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					IPAM: lbv1.Pool,
				},
			},
			wantErr: false,
		},
	}

	testsWorkloadType := []struct {
		name    string
		oldLb   *lbv1.LoadBalancer
		newLb   *lbv1.LoadBalancer
		wantErr bool
	}{
		{
			name: "WorkloadType can't be changed from empty to Cluster",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: "", // defaults to lbv1.VM
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			wantErr: true,
		},
		{
			name: "WorkloadType can't be changed from VM to Cluster",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.VM,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			wantErr: true,
		},
		{
			name: "WorkloadType can't be changed from Cluster to VM",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.VM,
				},
			},
			wantErr: true,
		},
		{
			name: "WorkloadType can't be changed from Cluster to empty",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: "",
				},
			},
			wantErr: true,
		},
		{
			name: "WorkloadType keeps Cluster",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			wantErr: false,
		},
		{
			name: "WorkloadType keeps VM",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.VM,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.VM,
				},
			},
			wantErr: false,
		},
		{
			name: "WorkloadType keeps empty",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: "",
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: "",
				},
			},
			wantErr: false,
		},
		{
			name: "WorkloadType changes from VM to empty",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.VM,
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: "",
				},
			},
			wantErr: false,
		},
		{
			name: "WorkloadType changes from empty to VM",
			oldLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: "",
				},
			},
			newLb: &lbv1.LoadBalancer{
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.VM,
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		err := checkListeners(tt.lb)
		if (err != nil) != tt.wantErr {
			t.Errorf("%q. checkListeners() error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
		if tt.wantErr && tt.errorKey != "" && !strings.Contains(err.Error(), tt.errorKey) {
			t.Errorf("%q, the return error %v does not include the keyword '%s'", tt.name, err, tt.errorKey)
		}
	}

	for _, tt := range testsHealtyCheck {
		if err := checkHealthyCheck(tt.lb); (err != nil) != tt.wantErr {
			t.Errorf("%q. checkHealthyCheck() error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
	}

	for _, tt := range testsIPAM {
		if err := checkIPAM(tt.oldLb, tt.newLb); (err != nil) != tt.wantErr {
			t.Errorf("%q. checkIPAM() error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
	}

	for _, tt := range testsWorkloadType {
		if err := checkWorkloadType(tt.oldLb, tt.newLb); (err != nil) != tt.wantErr {
			t.Errorf("%q. checkWorkloadType() error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
	}
}

func Test_BlockNewLBWhenGuestClusterIsOnRemove(t *testing.T) {

	tests := []struct {
		name     string
		lb       *lbv1.LoadBalancer
		vm       *kubevirtv1.VirtualMachine
		wantErr  bool
		errorKey string
	}{
		{
			name: "guest cluster is on remove with related vm, can't create new lb",
			lb: &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "removing",
					Name:      "lb1",
					Labels: map[string]string{
						utils.LabelKeyGuestClusterNameOnLB: "gc1",
					},
				},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			vm: &kubevirtv1.VirtualMachine{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "removing",
					Name:      "vm1",
					Labels: map[string]string{
						utils.LabelKeyHarvesterCreator:     utils.GuestClusterHarvesterNodeDriver,
						utils.LabelKeyGuestClusterNameOnVM: "gc1",
					},
					Annotations: map[string]string{
						utils.AnnotationKeyGuestClusterOnRemove: "true",
					},
				},
			},
			wantErr:  true,
			errorKey: "is being removed",
		},
		{
			name: "guest cluster has no vm, create new lb for backward compatibility",
			lb: &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "non-existing",
					Name:      "lb2",
					Labels: map[string]string{
						utils.LabelKeyGuestClusterNameOnLB: "gc1",
					},
				},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			vm:       &kubevirtv1.VirtualMachine{},
			wantErr:  false,
			errorKey: "",
		},
		{
			name: "guest cluster has normal vm, can create new lb",
			lb: &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "default",
					Name:      "lb3",
					Labels: map[string]string{
						utils.LabelKeyGuestClusterNameOnLB: "gc1",
					},
				},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			vm: &kubevirtv1.VirtualMachine{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "default",
					Name:      "vm1",
					Labels: map[string]string{
						utils.LabelKeyHarvesterCreator:     utils.GuestClusterHarvesterNodeDriver,
						utils.LabelKeyGuestClusterNameOnVM: "gc1",
					},
				},
			},
			wantErr:  false,
			errorKey: "",
		},
		{
			name: "lb guest cluster name missing, pass", // e.g. cloud-provider-harvester chart is not installed with a clustername
			lb: &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "removing",
					Name:      "lb1",
					Labels:    map[string]string{},
				},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			vm: &kubevirtv1.VirtualMachine{
				ObjectMeta: metav1.ObjectMeta{
					Namespace:   "removing",
					Name:        "vm1",
					Labels:      map[string]string{},
					Annotations: map[string]string{},
				},
			},
			wantErr:  false,
			errorKey: "",
		},
		{
			name: "lb guest cluster name is the default kubernetes, allow pass",
			lb: &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "removing",
					Name:      "lb1",
					Labels: map[string]string{
						utils.LabelKeyGuestClusterNameOnLB: defaultGuestClusterName,
					},
				},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			vm: &kubevirtv1.VirtualMachine{
				ObjectMeta: metav1.ObjectMeta{
					Namespace:   "removing",
					Name:        "vm1",
					Labels:      map[string]string{},
					Annotations: map[string]string{},
				},
			},
			wantErr:  false,
			errorKey: "",
		},
		{
			name: "lb guest cluster name is an empty string, pass for backward compatibility", // e.g. cloud-provider-harvester chart is installed with an empty clustername
			lb: &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "removing",
					Name:      "lb1",
					Labels: map[string]string{
						utils.LabelKeyGuestClusterNameOnLB: "",
					},
				},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			vm: &kubevirtv1.VirtualMachine{
				ObjectMeta: metav1.ObjectMeta{
					Namespace:   "removing",
					Name:        "vm1",
					Labels:      map[string]string{},
					Annotations: map[string]string{},
				},
			},
			wantErr:  false,
			errorKey: "",
		},
		{
			name: "vm guest cluster name missing, pass for backward compatibility", // case like the customized guest cluster, the VM does not include required label
			lb: &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "customized",
					Name:      "lb1",
					Labels: map[string]string{
						utils.LabelKeyGuestClusterNameOnLB: "gc1",
					},
				},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			vm: &kubevirtv1.VirtualMachine{
				ObjectMeta: metav1.ObjectMeta{
					Namespace:   "customized",
					Name:        "vm1",
					Labels:      map[string]string{},
					Annotations: map[string]string{},
				},
			},
			wantErr:  false,
			errorKey: "",
		},
		{
			name: "vm creator name missing, pass for backward compatibility", // case like the customized guest cluster, the VM does not include required label
			lb: &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "customized",
					Name:      "lb1",
					Labels: map[string]string{
						utils.LabelKeyGuestClusterNameOnLB: "gc1",
					},
				},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: lbv1.Cluster,
				},
			},
			vm: &kubevirtv1.VirtualMachine{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "customized",
					Name:      "vm1",
					Labels: map[string]string{
						utils.LabelKeyGuestClusterNameOnVM: "gc1",
					},
					Annotations: map[string]string{},
				},
			},
			wantErr:  false,
			errorKey: "",
		},
	}
	for _, tt := range tests {
		objs := []runtime.Object{tt.vm, tt.lb}
		clientset := fake.NewSimpleClientset(objs...)
		v := &validator{
			vmCache:  fakeclients.VirtualMachineCache(clientset.KubevirtV1().VirtualMachines),
			vmiCache: fakeclients.VirtualMachineInstanceCache(clientset.KubevirtV1().VirtualMachineInstances),
		}
		err := v.Create(nil, tt.lb)
		if (err != nil) != tt.wantErr {
			t.Errorf("%q. Create() error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
		if tt.wantErr && tt.errorKey != "" && !strings.Contains(err.Error(), tt.errorKey) {
			t.Errorf("%q, the return error %v does not include the keyword '%s'", tt.name, err, tt.errorKey)
		}
	}
}

func TestCheckServiceTemplate(t *testing.T) {
	tests := []struct {
		name         string
		workloadType lbv1.WorkloadType
		template     *lbv1.ServiceTemplate
		errorKey     string // empty: no error expected
	}{
		{
			name:         "VM type without template",
			workloadType: lbv1.VM,
		},
		{
			name:         "VM type with valid labels and annotations",
			workloadType: lbv1.VM,
			template: &lbv1.ServiceTemplate{
				Labels:      map[string]string{"app": "web", "example.com/team": "a"},
				Annotations: map[string]string{"external-dns.kubernetes.io/hostname": "a.example.com", "external-dns.kubernetes.io/ttl": "60"},
			},
		},
		{
			name:     "empty workload type defaults to VM and accepts a valid template",
			template: &lbv1.ServiceTemplate{Annotations: map[string]string{"external-dns.kubernetes.io/hostname": "a.example.com"}},
		},
		{
			name:         "invalid label key",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Labels: map[string]string{"-app": "web"}},
			errorKey:     "spec.serviceTemplate.labels: Invalid value",
		},
		{
			name:         "invalid label value",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Labels: map[string]string{"app": "web server"}},
			errorKey:     "spec.serviceTemplate.labels: Invalid value",
		},
		{
			name:         "invalid annotation key",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Annotations: map[string]string{"external dns/hostname": "a.example.com"}},
			errorKey:     "spec.serviceTemplate.annotations: Invalid value",
		},
		{
			name:         "annotations too long",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Annotations: map[string]string{"example.com/data": strings.Repeat("a", 256*1024)}},
			errorKey:     "spec.serviceTemplate.annotations: Too long",
		},
		{
			name:         "reserved label loadbalancer.harvesterhci.io/",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Labels: map[string]string{"loadbalancer.harvesterhci.io/servicelb": "false"}},
			errorKey:     "spec.serviceTemplate.labels[loadbalancer.harvesterhci.io/servicelb]: Forbidden",
		},
		{
			name:         "reserved label kube-vip.io/",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Labels: map[string]string{"kube-vip.io/ignore": "true"}},
			errorKey:     "spec.serviceTemplate.labels[kube-vip.io/ignore]: Forbidden",
		},
		{
			name:         "reserved label ovn.kubernetes.io/",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Labels: map[string]string{"ovn.kubernetes.io/vpc": "vpc1"}},
			errorKey:     "spec.serviceTemplate.labels[ovn.kubernetes.io/vpc]: Forbidden",
		},
		{
			name:         "reserved annotation loadbalancer.harvesterhci.io/",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Annotations: map[string]string{"loadbalancer.harvesterhci.io/namespace": "default"}},
			errorKey:     "spec.serviceTemplate.annotations[loadbalancer.harvesterhci.io/namespace]: Forbidden",
		},
		{
			name:         "reserved annotation kube-vip.io/",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Annotations: map[string]string{"kube-vip.io/loadbalancerIPs": "10.0.0.9"}},
			errorKey:     "spec.serviceTemplate.annotations[kube-vip.io/loadbalancerIPs]: Forbidden",
		},
		{
			name:         "reserved annotation ovn.kubernetes.io/",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Annotations: map[string]string{"ovn.kubernetes.io/vpc": "vpc1"}},
			errorKey:     "spec.serviceTemplate.annotations[ovn.kubernetes.io/vpc]: Forbidden",
		},
		{
			name:         "reserved annotation prefix in another case",
			workloadType: lbv1.VM,
			template:     &lbv1.ServiceTemplate{Annotations: map[string]string{"Kube-VIP.io/loadbalancerIPs": "10.0.0.9"}},
			errorKey:     "spec.serviceTemplate.annotations[Kube-VIP.io/loadbalancerIPs]: Forbidden",
		},
		{
			name:         "cluster type with labels",
			workloadType: lbv1.Cluster,
			template:     &lbv1.ServiceTemplate{Labels: map[string]string{"app": "web"}},
			errorKey:     "serviceTemplate can only be set on a VM type loadbalancer",
		},
		{
			name:         "cluster type with annotations",
			workloadType: lbv1.Cluster,
			template:     &lbv1.ServiceTemplate{Annotations: map[string]string{"external-dns.kubernetes.io/hostname": "a.example.com"}},
			errorKey:     "serviceTemplate can only be set on a VM type loadbalancer",
		},
		{
			name:         "cluster type with an empty template",
			workloadType: lbv1.Cluster,
			template:     &lbv1.ServiceTemplate{},
			errorKey:     "serviceTemplate can only be set on a VM type loadbalancer",
		},
		{
			name:         "cluster type without template",
			workloadType: lbv1.Cluster,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldLb := &lbv1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "lb1"},
				Spec: lbv1.LoadBalancerSpec{
					WorkloadType: tt.workloadType,
					Listeners:    []lbv1.Listener{{Name: "a", Port: 80, BackendPort: 80, Protocol: corev1.ProtocolTCP}},
				},
			}
			lb := oldLb.DeepCopy()
			lb.Spec.ServiceTemplate = tt.template
			v := &validator{}

			for op, err := range map[string]error{"create": v.Create(nil, lb), "update": v.Update(nil, oldLb, lb)} {
				if tt.errorKey == "" {
					if err != nil {
						t.Errorf("%s: unexpected error: %v", op, err)
					}
				} else if err == nil || !strings.Contains(err.Error(), tt.errorKey) {
					t.Errorf("%s: got error %v, expected an error with %q", op, err, tt.errorKey)
				}
			}
		})
	}
}
