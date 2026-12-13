# Particle simulation

Run `go run ./examples/multistage_particle_pipeline` from the repository root on a desktop with GPU compute support.

Two compute passes calculate gravity and repulsion, then bounce particles off the walls and central disk. The heaviest particles appear red and settle near the center. Early streaks and uneven settling reflect 32-bit floating-point rounding.

[View the settled simulation](screenshot.png) · [Follow development](https://github.com/snakeru/wgpu-particles)
