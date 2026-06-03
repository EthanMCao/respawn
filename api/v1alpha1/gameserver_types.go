/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// GameServerSpec defines the DESIRED state of a GameServer: what the user is
// asking the platform to run. The controller treats this as read-only input and
// never writes to it.
type GameServerSpec struct {
	// Game selects which game to run. Only Minecraft is supported today; modeling
	// it as an enum means adding a game later is an explicit, validated change.
	// +kubebuilder:validation:Enum=minecraft
	// +kubebuilder:default=minecraft
	// +optional
	Game string `json:"game,omitempty"`

	// Image is the container image for the game server.
	// +kubebuilder:default="itzg/minecraft-server"
	// +optional
	Image string `json:"image,omitempty"`

	// Version is the game version passed through to the image (for Minecraft,
	// a value like "1.21.4", or "LATEST").
	// +kubebuilder:default="LATEST"
	// +optional
	Version string `json:"version,omitempty"`

	// Port is the container port the game server listens on. Minecraft Java
	// edition uses 25565. The externally reachable NodePort is chosen by the
	// controller (a cluster concern), not specified here.
	// +kubebuilder:default=25565
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +optional
	Port int32 `json:"port,omitempty"`

	// IdleTimeoutSeconds is how long the server may sit with zero players before
	// the controller shuts it down (scale-to-zero). Set to 0 to disable auto-shutdown.
	// +kubebuilder:default=600
	// +kubebuilder:validation:Minimum=0
	// +optional
	IdleTimeoutSeconds int32 `json:"idleTimeoutSeconds,omitempty"`

	// Resources are the CPU/memory requests and limits applied to the server Pod.
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
}

// GameServerPhase is a coarse, human-readable lifecycle stage for a GameServer,
// modeled on the states an Agones GameServer moves through.
type GameServerPhase string

const (
	// GameServerPending means the resource exists but no Pod has been created yet.
	GameServerPending GameServerPhase = "Pending"
	// GameServerCreating means the Pod was created but is not yet running.
	GameServerCreating GameServerPhase = "Creating"
	// GameServerRunning means the Pod is running but not yet accepting players.
	GameServerRunning GameServerPhase = "Running"
	// GameServerReady means the server is up and reachable for players.
	GameServerReady GameServerPhase = "Ready"
	// GameServerIdle means the server is Ready but has had zero players past its timeout.
	GameServerIdle GameServerPhase = "Idle"
	// GameServerShuttingDown means the server is being torn down.
	GameServerShuttingDown GameServerPhase = "ShuttingDown"
	// GameServerTerminated means the Pod is gone.
	GameServerTerminated GameServerPhase = "Terminated"
)

// GameServerStatus defines the OBSERVED state of a GameServer: what the
// controller has learned about the real world. Only the controller writes here,
// and only through the /status subresource.
type GameServerStatus struct {
	// Phase is the current coarse lifecycle stage. Conditions (below) carry the
	// machine-readable detail behind it.
	// +optional
	Phase GameServerPhase `json:"phase,omitempty"`

	// Address is the host:port a player connects to, populated once the server
	// is reachable.
	// +optional
	Address string `json:"address,omitempty"`

	// Players is the live player count as last observed from the server.
	// +optional
	Players int32 `json:"players,omitempty"`

	// LastActiveTime is when a player was most recently seen; the idle timer is
	// measured from this instant.
	// +optional
	LastActiveTime *metav1.Time `json:"lastActiveTime,omitempty"`

	// conditions represent the current state of the GameServer resource.
	// Each condition has a unique type and reflects the status of a specific aspect.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=gs
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Players",type=integer,JSONPath=`.status.players`
// +kubebuilder:printcolumn:name="Address",type=string,JSONPath=`.status.address`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// GameServer is the Schema for the gameservers API
type GameServer struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of GameServer
	// +required
	Spec GameServerSpec `json:"spec"`

	// status defines the observed state of GameServer
	// +optional
	Status GameServerStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// GameServerList contains a list of GameServer
type GameServerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []GameServer `json:"items"`
}

func init() {
	SchemeBuilder.Register(&GameServer{}, &GameServerList{})
}
