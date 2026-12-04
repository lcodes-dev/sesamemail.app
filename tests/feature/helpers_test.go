package feature_test

// must keeps setup steps to one line: a failed step panics, which fails the test.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}

	return value
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
