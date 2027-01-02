Reads a position from a picture of a printed or drawn board, in his browser.
Nothing of the picture is sent anywhere.

- `take.ts`: opens the file that he picks, pastes or drops.
- `find.ts`: finds the boards in it. `read.ts`: reads the pieces. `model.ts`: runs
  the two models. All three run in `worker.ts`.
- `chess-tiles-v2.onnx` (boards of the sites) and `chess-tiles-print-v1.onnx`
  (printed books) come from [fenshot](https://github.com/scoriiu/fenshot),
  commit `bd13c283ea591ad985386ba16b9f1ce07ceed37c`, `packages/fenshot/model/`,
  unchanged. MIT, see `LICENSE-fenshot.txt`.

```
883f6a8e639e6d6b6399b3fda0508ad772e3c6f9cefa2e678a13f27b9fa6248d  chess-tiles-v2.onnx
ee2f53182b501e3a07e03bccf906b591acf8f720513bf61757a0ab88ea9d30d8  chess-tiles-print-v1.onnx
```
