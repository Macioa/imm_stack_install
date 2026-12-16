package securegen

// Ports generators/secure_gen/secure_genfile_template.ts.

import (
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// SecureGenfileTemplate is the text of a new secure genfile.
func SecureGenfileTemplate(n names.Names) string {
	return render("secure_genfile", tmpl.Vars{
		"singleSnake":      n.SingleSnake,
		"singleUpperCamel": n.SingleUpperCamel,
		"pluralSnake":      n.PluralSnake,
	})
}
