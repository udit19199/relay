package signature

const maxRouterSuffixLen = 128

var routerSuffixCharSet = base64AlphabetSet("")

func isValidRouterSuffix(suffix string) bool {
	if len(suffix) == 0 || len(suffix) > maxRouterSuffixLen {
		return false
	}
	for index := 0; index < len(suffix); index++ {
		if !routerSuffixCharSet[suffix[index]] {
			return false
		}
	}
	return true
}
