package clusterprovisioner

import (
	"errors"
	"testing"

	apimgmtv3 "github.com/rancher/rancher/pkg/apis/management.cattle.io/v3"
	v3fakes "github.com/rancher/rancher/pkg/generated/norman/management.cattle.io/v3/fakes"
	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func provisionedLocalCluster() *apimgmtv3.Cluster {
	c := &apimgmtv3.Cluster{
		ObjectMeta: metav1.ObjectMeta{Name: "local", ResourceVersion: "1"},
		Status:     apimgmtv3.ClusterStatus{Driver: apimgmtv3.ClusterDriverLocal},
	}
	// A generic engine config makes update() return right after persisting conditions.
	c.Spec.GenericEngineConfig = &apimgmtv3.MapStringInterface{}
	apimgmtv3.ClusterConditionProvisioned.True(c)
	apimgmtv3.ClusterConditionPending.True(c)
	// A timestamp in the past, so a rewrite would show as a change.
	for i := range c.Status.Conditions {
		c.Status.Conditions[i].LastUpdateTime = "2020-01-01T00:00:00Z"
	}
	return c
}

// TestProvisionAlreadyProvisionedWritesNothing guards against the write loop on the local cluster:
// provision() used to flip Provisioned to Unknown and back on every pass, rewriting status with a
// new lastUpdateTime each time.
func TestProvisionAlreadyProvisionedWritesNothing(t *testing.T) {
	writes := 0
	p := &Provisioner{Clusters: &v3fakes.ClusterInterfaceMock{
		UpdateStatusFunc: func(c *apimgmtv3.Cluster) (*apimgmtv3.Cluster, error) {
			writes++
			return c, nil
		},
	}}
	cluster := provisionedLocalCluster()

	got, err := p.provision(cluster.DeepCopy())
	assert.NoError(t, err)
	assert.Equal(t, 0, writes, "an already provisioned cluster should not have its status rewritten")
	assert.True(t, apimgmtv3.ClusterConditionProvisioned.IsTrue(got))
	assert.Equal(t, cluster.Status.Conditions, got.Status.Conditions, "conditions, timestamps included, should be untouched")
}

// TestProvisionNotYetProvisionedUsesDo checks the unchanged path: a cluster that isn't provisioned
// yet still goes through Do, which records a failed status write on the Provisioned condition.
func TestProvisionNotYetProvisionedUsesDo(t *testing.T) {
	p := &Provisioner{Clusters: &v3fakes.ClusterInterfaceMock{
		UpdateStatusFunc: func(c *apimgmtv3.Cluster) (*apimgmtv3.Cluster, error) {
			return nil, errors.New("boom")
		},
	}}
	cluster := provisionedLocalCluster()
	apimgmtv3.ClusterConditionPending.Unknown(cluster)

	got, err := p.provision(cluster)
	assert.Error(t, err)
	assert.True(t, apimgmtv3.ClusterConditionProvisioned.IsFalse(got))
	assert.Equal(t, "boom", apimgmtv3.ClusterConditionProvisioned.GetMessage(got))
}
