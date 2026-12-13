package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// GroupVersion is the group and version of the factory API.
var GroupVersion = schema.GroupVersion{Group: "factory.chainee.org", Version: "v1"}

// SchemeBuilder collects the types of this group.
var SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)

// AddToScheme registers the kinds with a scheme.
var AddToScheme = SchemeBuilder.AddToScheme

func addKnownTypes(s *runtime.Scheme) error {
	s.AddKnownTypes(GroupVersion,
		&Provider{}, &ProviderList{},
		&Team{}, &TeamList{},
		&Project{}, &ProjectList{},
		&Member{}, &MemberList{},
		&Budget{}, &BudgetList{},
		&Repository{}, &RepositoryList{},
		&Template{}, &TemplateList{},
		&Harness{}, &HarnessList{},
		&Agent{}, &AgentList{},
		&Room{}, &RoomList{},
		&AgentCapability{}, &AgentCapabilityList{},
	)
	metav1.AddToGroupVersion(s, GroupVersion)
	return nil
}
