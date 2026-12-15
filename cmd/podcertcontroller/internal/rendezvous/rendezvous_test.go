// Copyright 2026 The Agent Substrate Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package rendezvous

import (
	"fmt"
	"testing"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	clocktesting "k8s.io/utils/clock/testing"
	"k8s.io/utils/ptr"
)

func TestAssignedToThisReplicaIgnoresIncompleteLeases(t *testing.T) {
	const (
		namespace = "ate-system"
		self      = "replica-self"
		other     = "replica-other"
	)

	// An item the other replica would win if its Lease counted as live.
	var item string
	for i := 0; item == "" || Hash(item, []string{self, other}) != other; i++ {
		item = fmt.Sprintf("default/pcr-%d", i)
	}

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fresh := ptr.To(metav1.NewMicroTime(now))
	duration := ptr.To(int32(LeaseDuration.Seconds()))

	selfLease := coordinationv1.LeaseSpec{
		HolderIdentity:       ptr.To(self),
		LeaseDurationSeconds: duration,
		RenewTime:            fresh,
	}

	tests := []struct {
		name  string
		other coordinationv1.LeaseSpec
	}{
		{
			name: "no renewTime",
			other: coordinationv1.LeaseSpec{
				HolderIdentity:       ptr.To(other),
				LeaseDurationSeconds: duration,
			},
		},
		{
			name: "no holderIdentity",
			other: coordinationv1.LeaseSpec{
				LeaseDurationSeconds: duration,
				RenewTime:            fresh,
			},
		},
		{
			name: "no leaseDurationSeconds and renewTime in the past",
			other: coordinationv1.LeaseSpec{
				HolderIdentity: ptr.To(other),
				RenewTime:      ptr.To(metav1.NewMicroTime(now.Add(-time.Second))),
			},
		},
		{
			name:  "empty spec",
			other: coordinationv1.LeaseSpec{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := New(fake.NewClientset(), namespace, "app", self, "uid", clocktesting.NewFakeClock(now))
			for name, spec := range map[string]coordinationv1.LeaseSpec{self: selfLease, other: tc.other} {
				lease := &coordinationv1.Lease{
					ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name},
					Spec:       spec,
				}
				if err := h.leaseInformer.GetIndexer().Add(lease); err != nil {
					t.Fatalf("adding lease %q to the informer: %v", name, err)
				}
			}

			if !h.AssignedToThisReplica(t.Context(), item) {
				t.Errorf("item is not assigned to the only live replica; the incomplete Lease was counted as live")
			}
		})
	}
}
