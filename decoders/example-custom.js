({
  id: "example_custom",
  name: "Example Custom Protocol",
  description: "An example JavaScript decoder that reads 8-bit values on clock rising edges",
  requiredChannels: [
    {name: "clk", description: "Clock signal"},
    {name: "data", description: "Data signal"}
  ],
  decode: function(stream) {
    var edges = stream.risingEdges("clk");
    var frames = [];
    var byteVal = 0;
    var bitCount = 0;
    var frameStart = 0;

    for (var i = 0; i < edges.length; i++) {
      if (bitCount === 0) {
        frameStart = edges[i].timestamp;
      }
      var bit = stream.sample("data", edges[i].sampleIndex);
      byteVal = (byteVal << 1) | bit;
      bitCount++;

      if (bitCount === 8) {
        var hex = "0x" + ("0" + byteVal.toString(16).toUpperCase()).slice(-2);
        frames.push({
          start: frameStart,
          end: edges[i].timestamp,
          data: {value: hex},
          annotation: hex
        });
        byteVal = 0;
        bitCount = 0;
      }
    }
    return frames;
  },
  detectApplicability: function(stream) {
    return 0;
  }
})
