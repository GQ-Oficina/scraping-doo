
$('.savedListingUpdate').on('click', function () {
    var data = $(this).data();
    var note = $('#note-' + data.mlsid).val();
    var button = $(this);
    var params = {
        action : 'updatesave',
        leadid : data.leadid,
        mls    : data.mls,
        mlsid  : data.mlsid,
        newtext: note
    };
    $.ajax({
        beforeSend: function () {
            button.html('<i class="fa fa-refresh fa-spin" style="font-size: 1.05em; margin:0px"></i>');
        },
        url: ajaxPath,
        data: params,
        method: "POST",
        success: function (result) {
            button.html('Update');
        }});
});
