//go:build !gnui_release

package screen

// ImageStats adds up the image caches of every window: how many bytes of
// textures they hold, and how many images they have decoded so far.
func ImageStats() (gpuBytes int64, decodes int) {
	for _, p := range imagePolls {
		if c := p.cache.Value(); c != nil {
			st := c.Stats()
			gpuBytes += st.GPUBytes
			decodes += st.Decodes
		}
	}
	return gpuBytes, decodes
}
