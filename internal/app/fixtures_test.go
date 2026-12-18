package app

import "codeatlas/internal/resource"

func Sample() Environment {
	e := Environment{ID: "sockshop", Name: "Helidon Sock Shop", Revision: 1, Catalog: false}
	for _, v := range [][2]string{
		{"orders", "000a6c13458dc299b591c4a132b5414e11c4143b"},
		{"payment", "20c886ce611f937bdb608885eb238f8e76a14143"},
		{"shipping", "7a2e1b8330c374f9b59b9cceb020f9e018c33342"},
	} {
		e.Repos = append(e.Repos, resource.Repo{ID: "gh/" + v[0], URL: "https://github.com/helidon-sockshop/" + v[0], Ref: v[1]})
	}
	return e
}
