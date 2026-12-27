package terraform

import "testing"

func TestExtractModule(t *testing.T) {
	tests := []struct {
		name     string
		address  string
		expected string
	}{
		{
			name:     "root resource has no module",
			address:  "aws_instance.web",
			expected: "",
		},
		{
			name:     "single module prefix",
			address:  "module.vpc.aws_subnet.main",
			expected: "module.vpc",
		},
		{
			name:     "nested modules fully preserved",
			address:  "module.vpc.module.subnets.aws_subnet.a",
			expected: "module.vpc.module.subnets",
		},
		{
			name:     "deeply nested modules",
			address:  "module.a.module.b.module.c.aws_instance.web",
			expected: "module.a.module.b.module.c",
		},
		{
			name:     "indexed resource in module",
			address:  "module.ecs.aws_ecs_service.svc[0]",
			expected: "module.ecs",
		},
		{
			name:     "indexed resource in nested module",
			address:  "module.vpc.module.subnets.aws_subnet.private[1]",
			expected: "module.vpc.module.subnets",
		},
		{
			name:     "data source has no module",
			address:  "data.aws_ami.latest",
			expected: "",
		},
		{
			name:     "module keyword alone at end",
			address:  "module.vpc",
			expected: "module.vpc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractModule(tt.address)
			if result != tt.expected {
				t.Errorf("ExtractModule(%q) = %q, want %q", tt.address, result, tt.expected)
			}
		})
	}
}
