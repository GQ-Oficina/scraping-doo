(function (window, document, undefined) {

    var player = document.getElementById('vpPlayer');

    if(player && player.dataset && player.dataset.streamkey) {
        var streamKey = player.dataset.streamkey;
        if(streamKey.length) {
            new vpStreaming.player("vpPlayer", {
                streamKey: streamKey
            });
        }
    }

})(window, document);
